"""OpenAPI-vs-server contract: paths, schemas, and real error codes."""

from __future__ import annotations

import hashlib
import json
import sqlite3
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

    def test_surface_is_exactly_the_implemented_paths(self):
        self.assertEqual(
            set(self.spec["paths"]),
            {
                "/api/v1/items/{itemId}",
                "/api/v1/spells/{spellId}",
                "/api/v1/quests/{questId}",
                "/api/v1/npcs/{npcId}",
                "/api/v1/objects/{objectId}",
                "/zones/{zoneId}",
                "/api/v1/dungeons/{mapId}",
                "/api/v1/item-sets/{itemSetId}",
                "/api/v1/zones/{zoneId}",
                "/api/v1/reputation",
                "/api/v1/vendors",
                "/api/v1/vendors/{npcId}",
                "/api/v1/trainers",
                "/api/v1/trainers/{npcId}",
                "/api/v1/factions/{factionId}",
                "/api/v1/factions/{factionId}/quests",
                "/api/v1/quests",
                "/api/v1/items",
                "/api/v1/search",
                "/api/v1/ask",
                "/api/v1/manifest",
                "/api/v1/coverage",
                "/api/v1/diff",
                "/api/v1/diff/{kind}",
                "/api/v1/data-releases",
                "/api/v1/data-releases/{releaseId}",
                "/api/v1/openapi.json",
                "/embed/tooltips.js",
                "/embed",
                "/model-files/{name}",
            },
        )
        for old in ("/items/{itemId}", "/spells/{spellId}", "/gaps", "/manifest"):
            self.assertNotIn(old, self.spec["paths"])

    def test_error_codes_are_documented(self):
        detail = self.spec["paths"]["/api/v1/items/{itemId}"]["get"]["responses"]
        self.assertEqual(set(detail), {"200", "400", "404", "503"})
        spell = self.spec["paths"]["/api/v1/spells/{spellId}"]["get"]["responses"]
        self.assertEqual(set(spell), {"200", "400", "404", "503"})
        quest = self.spec["paths"]["/api/v1/quests/{questId}"]["get"]["responses"]
        self.assertEqual(set(quest), {"200", "400", "404", "503"})
        npc = self.spec["paths"]["/api/v1/npcs/{npcId}"]["get"]["responses"]
        self.assertEqual(set(npc), {"200", "400", "404", "503"})
        obj = self.spec["paths"]["/api/v1/objects/{objectId}"]["get"]["responses"]
        self.assertEqual(set(obj), {"200", "400", "404", "503"})
        dungeon = self.spec["paths"]["/api/v1/dungeons/{mapId}"]["get"]["responses"]
        self.assertEqual(set(dungeon), {"200", "400", "404", "503"})
        item_set = self.spec["paths"]["/api/v1/item-sets/{itemSetId}"]["get"]["responses"]
        self.assertEqual(set(item_set), {"200", "400", "404", "503"})
        zone = self.spec["paths"]["/api/v1/zones/{zoneId}"]["get"]["responses"]
        self.assertEqual(set(zone), {"200", "400", "404", "503"})
        self.assertIn("ZoneLevelRange", self.components)
        self.assertIn("level_range", self.components["ZoneRecord"]["allOf"][1]["properties"])
        hit_kind = self.components["SearchHit"]["properties"]["kind"]["enum"]
        self.assertEqual(hit_kind, ["item", "spell", "quest", "npc", "object", "zone", "faction", "reputation", "item_set", "dungeon"])
        search = self.spec["paths"]["/api/v1/search"]["get"]["responses"]
        self.assertEqual(set(search), {"200", "400", "429", "503"})
        ask = self.spec["paths"]["/api/v1/ask"]["get"]["responses"]
        self.assertEqual(set(ask), {"200", "400", "429", "503"})
        manifest = self.spec["paths"]["/api/v1/manifest"]["get"]["responses"]
        self.assertEqual(set(manifest), {"200", "503"})
        reputation = self.spec["paths"]["/api/v1/reputation"]["get"]["responses"]
        self.assertEqual(set(reputation), {"200", "400", "503"})
        for list_path in ("/api/v1/quests", "/api/v1/items"):
            responses = self.spec["paths"][list_path]["get"]["responses"]
            self.assertEqual(set(responses), {"200", "400", "404", "503"}, list_path)

    def test_zone_name_fields_documented(self):
        for schema_name in ("QuestRecord", "NpcRecord", "ObjectRecord"):
            fields = self.components[schema_name]["allOf"][1]["properties"]["fields"]
            props = fields["properties"]
            self.assertEqual(props["zone_name"]["type"], ["string", "null"], schema_name)
            self.assertEqual(props["zone_name_source"]["type"], ["string", "null"], schema_name)
            self.assertIn("AreaTable", fields["description"], schema_name)
            self.assertIn("QuestSort", fields["description"], schema_name)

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
        # Display fields ride along so clients need no per-result detail fetch.
        row = next(r for r in data["results"] if r["kind"] == "item" and r["id"] == 25)
        self.assertEqual(row["quality_id"], 1)
        self.assertEqual(row["icon_id"], 135274)
        self.assertTrue(
            all(
                set(r) == {"kind", "id", "name", "path", "quality_id", "icon_id"}
                for r in data["results"]
            )
        )
        self.assertEqual(row["path"], "/items/25")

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

    def test_search_hit_declares_quality_and_icon(self):
        hit = self.components["SearchHit"]
        self.assertEqual(
            set(hit["required"]), {"kind", "id", "name", "path", "quality_id", "icon_id"}
        )
        self.assertIn("null", hit["properties"]["quality_id"]["type"])
        self.assertIn("null", hit["properties"]["icon_id"]["type"])

    def test_search_reports_uncapped_total_and_capped(self):
        # 2 matches exist for "Test" in the fixture export; limit=1 hides one.
        status, data, _ = self._get("/api/v1/search?q=Test&limit=1")
        self.assertEqual(status, 200)
        validate_schema(data, "SearchResult", self.components)
        self.assertEqual(data["count"], 1)
        self.assertEqual(len(data["results"]), 1)
        self.assertEqual(data["total"], 2)
        self.assertTrue(data["capped"])

        status, data, _ = self._get("/api/v1/search?q=Worn")
        self.assertEqual(status, 200)
        validate_schema(data, "SearchResult", self.components)
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["total"], data["count"])
        self.assertFalse(data["capped"])

    def test_search_result_declares_total_and_capped(self):
        schema = self.components["SearchResult"]
        self.assertEqual(
            set(schema["required"]),
            {"query", "limit", "count", "total", "capped", "results"},
        )
        self.assertEqual(schema["properties"]["total"]["type"], "integer")
        self.assertEqual(schema["properties"]["capped"]["type"], "boolean")

    def test_search_quality_is_null_without_sparse_row(self):
        # Item 17 exists in Item but has no ItemSparse row: quality is unknown,
        # so the hit carries null and still validates against the schema.
        status, data, _ = self._get("/api/v1/search?q=17")
        self.assertEqual(status, 200)
        validate_schema(data, "SearchResult", self.components)
        row = next(r for r in data["results"] if r["kind"] == "item" and r["id"] == 17)
        self.assertIsNone(row["quality_id"])
        self.assertIsNone(row["icon_id"])

    def test_manifest_contract(self):
        status, data, _ = self._get("/api/v1/manifest")
        self.assertEqual(status, 200)
        validate_schema(data, "Manifest", self.components)
        self.assertEqual(data["build"]["version"], "1.60.1.71542")
        self.assertEqual(set(data["code"]), {"sha", "short", "source"})
        self.assertIn(data["code"]["source"], {"env", "git", "unknown"})
        self.assertEqual(data["code"]["short"], data["code"]["sha"][:7])
        self.assertEqual(data["schema_version"], 1)

    def test_manifest_declares_code_block(self):
        schema = self.components["Manifest"]
        self.assertIn("code", schema["required"])
        code = schema["properties"]["code"]
        self.assertEqual(set(code["required"]), {"sha", "short", "source"})
        self.assertEqual(code["properties"]["source"]["enum"], ["env", "git", "unknown"])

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


class AskRouteTests(unittest.TestCase):
    def setUp(self):
        if yaml is None or validate is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        self.spec = yaml.safe_load(OPENAPI.read_text(encoding="utf-8"))
        self.components = self.spec["components"]["schemas"]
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

    def test_ask_contract_item_fact(self):
        status, data, _ = self._get("/api/v1/ask?q=What%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "answered")
        self.assertEqual(data["intent"], "item.fact")
        self.assertEqual(data["main"], "Item level 2")
        self.assertIn("Worn Shortsword", data["body"])
        self.assertEqual(data["session_mode"], "stateless")
        self.assertEqual(data["build"]["version"], "1.60.1.71542")
        self.assertTrue(data["trace"])
        self.assertTrue(all(isinstance(chip, str) for chip in data["trace"]))

    def test_ask_contract_compare(self):
        status, data, _ = self._get("/api/v1/ask?q=Compare%20item%2018%20and%20item%2025.")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "answered")
        self.assertEqual(data["intent"], "compare.items")
        self.assertTrue(data["main"].startswith("Compare"))
        self.assertIn("Test Sword", data["body"])
        self.assertTrue(data["trace"])

    def test_ask_contract_spell_compare(self):
        status, data, _ = self._get("/api/v1/ask?q=Compare%20spell%202%20and%20spell%201.")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["intent"], "compare.spells")
        self.assertTrue(data["main"].startswith("Compare"))
        self.assertIsNone(data["rank"])

    def test_ask_contract_rank(self):
        status, data, _ = self._get("/api/v1/ask?q=Highest%20item%20level%20weapons.")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "answered")
        self.assertEqual(data["intent"], "rank.items")
        self.assertEqual(data["main"], "Top item level: Test Sword")
        rank = data["rank"]
        self.assertEqual(rank["metric"], "item_level")
        self.assertEqual(rank["rows"][0]["name"], "Test Sword")
        self.assertEqual(rank["total_matching"], 2)
        self.assertFalse(rank["tied_at_boundary"])

    def test_ask_not_found_is_200_with_explicit_status(self):
        status, data, _ = self._get("/api/v1/ask?q=What%20is%20the%20item%20level%20of%20Flying%20Pig%3F")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "not_found")
        self.assertIn("No match", data["main"])
        self.assertIn("Reported, not guessed", data["body"])
        # An unknown term earns no suggestions.
        self.assertEqual(data["suggestions"], [])

    def test_ask_not_found_suggestions_are_linked_rows(self):
        # Natural phrasing misses, but the unique near-match is offered as a
        # suggestion row (kind+id link to the record), never as the answer.
        status, data, _ = self._get("/api/v1/ask?q=how%20do%20I%20get%20Test%20Swords%3F")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "not_found")
        rows = data["suggestions"]
        self.assertEqual(rows, [{"kind": "item", "id": 18, "name": "Test Sword"}])
        self.assertLessEqual(len(rows), 3)
        self.assertIn("Did you mean", data["body"])
        self.assertIn("Suggestions only", data["body"])

    def test_ask_ambiguous_is_200(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()
        status, data, _ = self._get("/api/v1/ask?q=What%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "ambiguous")
        self.assertIn("possible matches", data["main"])

    def test_ask_ambiguous_candidates_are_linked_rows(self):
        # A DEPRECATED clone is demoted, never hidden, and every row carries
        # the name, item level, quality and record key a client needs to link it.
        conn = sqlite3.connect(self.db)
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (26, 2, 7, 1, 21, 1)"
        )
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, RequiredLevel, "
            "OverallQualityID, InventoryType) VALUES (26, 'Worn Shortsword DEPRECATED', '', 3, 1, 1, 21)"
        )
        conn.commit()
        conn.close()
        status, data, _ = self._get("/api/v1/ask?q=What%20is%20the%20item%20level%20of%20Worn%20Shortsword%3F")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "ambiguous")
        rows = data["candidates"]
        self.assertEqual([row["id"] for row in rows], [25, 26])
        self.assertEqual(rows[0]["kind"], "item")
        self.assertEqual(rows[0]["name"], "Worn Shortsword")
        self.assertEqual(rows[0]["item_level"], 2)
        self.assertEqual(rows[0]["quality_id"], 1)
        self.assertEqual(rows[0]["quality"], "common")
        self.assertFalse(rows[0]["deprecated"])
        self.assertTrue(rows[1]["deprecated"])
        self.assertIn("item level 2", data["body"])
        self.assertIn("quality common", data["body"])
        self.assertIn("DEPRECATED", data["body"])

    def test_ask_multi_field_claim_inlines_spell_effect_values(self):
        conn = sqlite3.connect(self.db)
        conn.execute(
            "CREATE TABLE SpellEffect(SpellID INTEGER, EffectIndex INTEGER, "
            "EffectBasePointsF REAL, ScalingClass INTEGER)"
        )
        conn.execute(
            "UPDATE Spell SET Description_lang = ?, AuraDescription_lang = ? WHERE ID = 2",
            (
                "Attack speed increased by $s1%\r\nMovement speed increased by $s2%",
            )
            * 2,
        )
        conn.executemany(
            "INSERT INTO SpellEffect(SpellID, EffectIndex, EffectBasePointsF, ScalingClass) "
            "VALUES (?,?,?,?)",
            [(2, 0, 50.0, 0), (2, 1, 25.0, 0)],
        )
        conn.commit()
        conn.close()
        status, data, _ = self._get("/api/v1/ask?q=Tell%20me%20about%20spell%202.")
        self.assertEqual(status, 200)
        validate_schema(data, "AskResult", self.components)
        self.assertEqual(data["status"], "answered")
        # One claim: no field labels, no duplicate sentence, numbers inlined.
        self.assertEqual(
            data["main"],
            "Spark — Sub, Attack speed increased by 50%, Movement speed increased by 25%",
        )
        self.assertIn("Spark", data["body"])
        self.assertTrue(any("description" in chip for chip in data["trace"]))

    def test_ask_claim_names_unresolved_placeholder(self):
        conn = sqlite3.connect(self.db)
        conn.execute("UPDATE Spell SET Description_lang = 'Stuns for $d.' WHERE ID = 2")
        conn.commit()
        conn.close()
        status, data, _ = self._get("/api/v1/ask?q=What%20does%20spell%202%20do%3F")
        self.assertEqual(status, 200)
        self.assertEqual(data["status"], "answered")
        self.assertIn("Stuns for $d.", data["main"])
        self.assertIn("(unresolved: $d)", data["main"])


    def test_ask_missing_or_blank_q_is_400(self):
        for path in ("/api/v1/ask", "/api/v1/ask?q=", "/api/v1/ask?q=%20%20"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data["error"], "query_required", path)

    def test_ask_is_deterministic(self):
        path = "/api/v1/ask?q=What%20is%20the%20item%20level%20of%20item%2025%3F"
        first_status, _, first_body = self._get(path)
        second_status, _, second_body = self._get(path)
        self.assertEqual(first_status, 200)
        self.assertEqual(second_status, 200)
        self.assertEqual(first_body, second_body)

    # -- DIFF-PAGE-BRIEF slices 1+3: diff + data-release surface --------------

    def test_diff_and_release_paths_documented(self):
        for path, codes in (
                ("/api/v1/diff", {"200", "503"}),
                ("/api/v1/diff/{kind}", {"200", "400", "404", "503"}),
                ("/api/v1/data-releases", {"200", "400", "404", "503"}),
                ("/api/v1/data-releases/{releaseId}", {"200", "404", "503"})):
            with self.subTest(path=path):
                detail = self.spec["paths"][path]["get"]["responses"]
                self.assertEqual(set(detail), codes)
                for code in detail:
                    self.assertIn("application/json", detail[code]["content"])

    def test_manifest_schema_declares_release_block(self):
        manifest_schema = self.components["Manifest"]
        self.assertIn("release", manifest_schema["properties"])
        # additive only: the block is not a required key
        self.assertNotIn("release", manifest_schema["required"])
        block = self.components["ReleaseBlock"]["properties"]
        self.assertEqual(set(block), {"id", "created_at", "policy",
                                      "diff_available", "matches_served",
                                      "mismatched", "note"})
        self.assertEqual(block["matches_served"]["type"], ["boolean", "null"])
        self.assertEqual(block["mismatched"]["type"], "array")
        self.assertEqual(block["mismatched"]["items"]["type"], "string")
        self.assertNotIn("required", self.components["ReleaseBlock"])

    def test_served_manifest_release_block_explicit_when_unattached(self):
        # The contract server attaches no release index: the block is
        # explicit nulls + a note — never a fabricated id.
        status, data, _ = self._get("/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertEqual(
            data["release"],
            {"id": None, "created_at": None, "policy": None,
             "diff_available": False, "matches_served": None,
             "mismatched": [], "note": "no data release recorded"})
        validate_schema(data, "Manifest", self.components)

    def test_diff_routes_503_without_attached_artifact(self):
        for path in ("/api/v1/diff", "/api/v1/diff/item"):
            with self.subTest(path=path):
                status, data, _ = self._get(path)
                self.assertEqual(status, 503)
                self.assertEqual(data["error"], "diff_not_configured")
        for path in ("/api/v1/data-releases",
                     "/api/v1/data-releases/v2026.12.1"):
            with self.subTest(path=path):
                status, data, _ = self._get(path)
                self.assertEqual(status, 503)
                self.assertEqual(data["error"], "releases_not_configured")

    def test_data_release_served_check_contract(self):
        self.assertEqual(self.spec["info"]["version"], "0.6.2")
        dr = self.components["DataRelease"]
        self.assertIn("served_check", dr["properties"])
        self.assertNotIn("served_check", dr["required"])
        sc_schema = self.components["ServedCheck"]
        self.assertEqual(
            set(sc_schema["required"]),
            {"release_current", "ok", "matched", "total", "checks"},
        )
        item_schema = self.components["ServedCheckItem"]
        self.assertEqual(
            item_schema["properties"]["status"]["enum"],
            ["match", "mismatch", "not_checked", "not_recorded", "unverified"],
        )
        idx_path = Path(self.tmp.name) / "rel-index.json"
        idx_path.write_text(json.dumps({
            "schema_version": 1,
            "releases": [{
                "id": "v2026.12.1",
                "created_at": "2026-12-23T12:00:00Z",
                "build": {
                    "product": "wowf",
                    "version": "1.60.1.71542",
                    "build_key": "8974db196b2e67b4609f41ce1a88f552",
                },
                "layers": [{
                    "artifact": "export.sqlite",
                    "layer": "client",
                    "sha256": hashlib.sha256(Path(self.db).read_bytes()).hexdigest(),
                }],
                "diff": None,
                "repin_trigger": "build-pin-change",
                "policy": {"diff_publish": "live_only"},
            }],
        }), encoding="utf-8")
        srv = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, release_index=str(idx_path),
        )
        t = threading.Thread(target=srv.serve_forever, daemon=True)
        t.start()
        try:
            port = srv.server_address[1]
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/api/v1/data-releases/v2026.12.1",
                timeout=5,
            ) as resp:
                self.assertEqual(resp.status, 200)
                data = json.loads(resp.read().decode())
            validate_schema(data, "DataRelease", self.components)
            self.assertIn("served_check", data)
            # The manifest release block carries the D7-ruled flag fields
            # and validates against ReleaseBlock.
            with urllib.request.urlopen(
                f"http://127.0.0.1:{port}/api/v1/manifest", timeout=5,
            ) as resp:
                self.assertEqual(resp.status, 200)
                man = json.loads(resp.read().decode())
            validate_schema(man, "Manifest", self.components)
            self.assertIn(man["release"]["matches_served"], (True, False))
            self.assertIsInstance(man["release"]["mismatched"], list)
            self.assertEqual(man["release"]["matches_served"], data["served_check"]["ok"])
        finally:
            srv.shutdown()
            srv.server_close()
            t.join(timeout=5)


if __name__ == "__main__":
    unittest.main()
