"""OpenAPI-vs-server contract: paths, schemas, and real error codes."""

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

try:
    import yaml
    from jsonschema import validate
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None
    validate = None

from test_notthott import make_db  # noqa: E402
from notthott.server import make_server  # noqa: E402


TOOLKIT = Path(__file__).resolve().parents[1]
OPENAPI = TOOLKIT / "openapi.yaml"


def resolve_refs(node, components, _seen=None):
    """Resolve local OpenAPI $refs so jsonschema can validate responses."""
    if _seen is None:
        _seen = set()
    if isinstance(node, dict):
        if "$ref" in node:
            ref = node["$ref"].split("/")[-1]
            if ref in _seen:
                return {}
            _seen.add(ref)
            return resolve_refs(components[ref], components, _seen)
        return {key: resolve_refs(value, components, _seen) for key, value in node.items()}
    if isinstance(node, list):
        return [resolve_refs(item, components, _seen) for item in node]
    return node


def validate_schema(instance, schema_name, components):
    schema = resolve_refs(components[schema_name], components)
    validate(instance=instance, schema=schema)


class ContractTests(unittest.TestCase):
    @classmethod
    def setUpClass(cls):
        if yaml is None or validate is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        cls.spec = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
        cls.components = cls.spec["components"]["schemas"]

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_db(self.db)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self.httpd = make_server(self.db, self.audit, "127.0.0.1", 0, log_path=self.log)
        self.port = self.httpd.server_address[1]
        self.thread = threading.Thread(target=self.httpd.serve_forever, daemon=True)
        self.thread.start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.thread.join(timeout=5)
        self.tmp.cleanup()

    def _get(self, path: str) -> tuple[int, dict, str]:
        url = f"http://127.0.0.1:{self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                body = resp.read().decode()
                return resp.status, (json.loads(body) if body else {}), body
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            try:
                data = json.loads(body) if body else {}
            except json.JSONDecodeError:
                data = {}
            return exc.code, data, body

    def test_surface_is_exactly_the_four_implemented_paths(self):
        self.assertEqual(
            set(self.spec["paths"]),
            {
                "/api/v1/items/{itemId}",
                "/api/v1/spells/{spellId}",
                "/api/v1/search",
                "/api/v1/manifest",
            },
        )
        for old in ("/items/{itemId}", "/spells/{spellId}", "/gaps", "/manifest"):
            self.assertNotIn(old, self.spec["paths"])

    def test_error_codes_are_documented(self):
        detail = self.spec["paths"]["/api/v1/items/{itemId}"]["get"]["responses"]
        self.assertEqual(set(detail), {"200", "400", "404", "503"})
        spell = self.spec["paths"]["/api/v1/spells/{spellId}"]["get"]["responses"]
        self.assertEqual(set(spell), {"200", "400", "404", "503"})
        search = self.spec["paths"]["/api/v1/search"]["get"]["responses"]
        self.assertEqual(set(search), {"200", "400", "429", "503"})
        manifest = self.spec["paths"]["/api/v1/manifest"]["get"]["responses"]
        self.assertEqual(set(manifest), {"200", "503"})

    def test_search_parameters_are_capped(self):
        params = self.spec["paths"]["/api/v1/search"]["get"]["parameters"]
        q = next(p for p in params if p["name"] == "q")
        limit = next(p for p in params if p["name"] == "limit")
        self.assertTrue(q["required"])
        self.assertEqual(q["schema"]["minLength"], 1)
        self.assertEqual(limit["schema"]["maximum"], 20)
        self.assertEqual(limit["schema"]["minimum"], 1)

    def test_item_and_spell_schemas_match_responses(self):
        status, data, _ = self._get("/api/v1/items/25")
        self.assertEqual(status, 200)
        validate_schema(data, "ItemRecord", self.components)

        status, data, _ = self._get("/api/v1/spells/1")
        self.assertEqual(status, 200)
        validate_schema(data, "SpellRecord", self.components)

        status, data, _ = self._get("/api/v1/spells/3")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertIn("spell_text_missing", data["gaps"])
        validate_schema(data, "SpellRecord", self.components)

    def test_not_found_is_404_with_explicit_record(self):
        status, data, _ = self._get("/api/v1/items/999")
        self.assertEqual(status, 404)
        self.assertEqual(data["availability"], "not_available")
        self.assertEqual(data["gaps"], ["item_not_found"])
        validate_schema(data, "ItemRecord", self.components)

        status, data, _ = self._get("/api/v1/spells/999")
        self.assertEqual(status, 404)
        self.assertEqual(data["gaps"], ["spell_not_found"])
        validate_schema(data, "SpellRecord", self.components)

    def test_search_contract_and_cap(self):
        status, data, _ = self._get("/api/v1/search?q=Worn")
        self.assertEqual(status, 200)
        validate_schema(data, "SearchResult", self.components)
        self.assertLessEqual(data["count"], 20)
        self.assertTrue(any(r["id"] == 25 and r["kind"] == "item" for r in data["results"]))

        for path, code in (
            ("/api/v1/search", 400),
            ("/api/v1/search?q=", 400),
            ("/api/v1/search?q=Worn&limit=0", 400),
            ("/api/v1/search?q=Worn&limit=21", 400),
            ("/api/v1/search?q=Worn&limit=abc", 400),
        ):
            status, data, _ = self._get(path)
            self.assertEqual(status, code, path)
            self.assertIn("error", data)

    def test_manifest_contract(self):
        status, data, _ = self._get("/api/v1/manifest")
        self.assertEqual(status, 200)
        validate_schema(data, "Manifest", self.components)
        self.assertEqual(data["build"]["version"], "1.60.1.71542")

    def test_invalid_id_is_400(self):
        for path in ("/api/v1/items/notanint", "/api/v1/spells/0", "/api/v1/items/-1"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data["error"], "invalid_id")

    def test_503_when_db_unavailable(self):
        httpd = make_server(
            str(Path(self.tmp.name) / "missing.sqlite"),
            self.audit,
            "127.0.0.1",
            0,
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            for path in ("/api/v1/items/25", "/api/v1/spells/1", "/api/v1/search?q=Worn", "/api/v1/manifest"):
                url = f"http://127.0.0.1:{port}{path}"
                try:
                    urllib.request.urlopen(url, timeout=5)
                    self.fail(f"expected 503 for {path}")
                except urllib.error.HTTPError as exc:
                    body = json.loads(exc.read().decode())
                    exc.close()
                    self.assertEqual(exc.code, 503, path)
                    self.assertEqual(body["error"], "unavailable")
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)

    def test_429_with_low_limit(self):
        httpd = make_server(
            self.db,
            self.audit,
            "127.0.0.1",
            0,
            rate_limits={"search": 1},
        )
        port = httpd.server_address[1]
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        try:
            url = f"http://127.0.0.1:{port}/api/v1/search?q=Worn"
            urllib.request.urlopen(url, timeout=5).close()
            try:
                urllib.request.urlopen(url, timeout=5)
                self.fail("expected 429")
            except urllib.error.HTTPError as exc:
                body = json.loads(exc.read().decode())
                exc.close()
                self.assertEqual(exc.code, 429)
                self.assertEqual(body["error"], "rate_limited")
                self.assertIn("Retry-After", exc.headers)
        finally:
            httpd.shutdown()
            httpd.server_close()
            thread.join(timeout=5)


if __name__ == "__main__":
    unittest.main()
