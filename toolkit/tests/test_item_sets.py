"""Item-set detail tests on synthetic client+world fixtures.

No real export rows: hand-written miniatures shaped like the measured
ItemSet table (ID, Name_lang, SetFlags, RequiredSkill, RequiredSkillRank,
ItemID_0..16) pinning the Wave 2 cases: fully ItemSparse-nameable sets,
world-only-nameable sets, sets with zero named members (honest partial,
never guessed names), a zero-slot set, and the 404 shape.
"""

from __future__ import annotations

import json
import re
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
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_notthott import make_db  # noqa: E402
from notthott import schema  # noqa: E402
from notthott.server import make_server  # noqa: E402

COMMIT = "0123456789abcdef0123456789abcdef01234567"
TARGET_BUILD = "1.60.1.69893"
RETRIEVED = "2026-12-22T00:00:00+00:00"
CLIENT_BUILD = "1.60.1.71542"
PROV = ("world:questie", COMMIT, TARGET_BUILD, RETRIEVED)

MEMBER_NAME_MISSING_REASON = (
    "Member names not available in this export for one or more items in this set."
)

SLOT_COLS = ", ".join(f"ItemID_{i} INTEGER" for i in range(17))


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute(
            "CREATE TABLE ItemSet (ID INTEGER, Name_lang TEXT, SetFlags INTEGER, "
            f"RequiredSkill INTEGER, RequiredSkillRank INTEGER, {SLOT_COLS})"
        )

        def slots(ids):
            row = list(ids) + [0] * (17 - len(ids))
            return ", ".join("?" * 17), row

        sets = [
            (1, "Synthetic Gladiator", 0, 0, 0, [101, 102, 103]),
            (41, "Synthetic Pair", 0, 0, 0, [201, 202]),
            (201, "Synthetic Regalia", 0, 0, 0, [301, 302, 303]),
            (500, "Synthetic Unnamed", 0, 42, 7, [401, 402]),
            (600, "Synthetic Empty", 0, 0, 0, []),
            (700, "Synthetic Mixed", 0, 0, 0, [101, 401]),
        ]
        for sid, name, flags, skill, rank, ids in sets:
            placeholders, row = slots(ids)
            conn.execute(
                f"INSERT INTO ItemSet VALUES (?,?,?,?,?,{placeholders})",
                (sid, name, flags, skill, rank, *row),
            )
        conn.executemany(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (?,?,?,?,?,?)",
            [(i, 4, 0, 0, 1, 0) for i in (101, 102, 103, 201, 202, 301, 302, 303, 401, 402)],
        )
        conn.executemany(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, "
            "RequiredLevel, OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
            [
                (101, "Synthetic Helm", "", 10, 1, 2, 1),
                (102, "Synthetic Chest", "", 10, 1, 2, 1),
                (103, "Synthetic Boots", "", 10, 1, 2, 1),
                (201, "Synthetic Blade A", "", 10, 1, 2, 1),
                (202, "Synthetic Blade B", "", 10, 1, 2, 1),
            ],
        )
        conn.execute(
            "CREATE TABLE ItemSetSpell (ID INTEGER PRIMARY KEY, ChrSpecID INTEGER, "
            "SpellID INTEGER, TraitSubTreeID INTEGER, Threshold INTEGER, ItemSetID INTEGER)"
        )
        conn.executemany(
            "INSERT INTO ItemSetSpell VALUES (?,?,?,?,?,?)",
            [
                (1, 0, 1, 0, 2, 1),
                (2, 0, 2, 0, 3, 1),
                (3, 0, 2, 0, 2, 201),
                (4, 0, 999, 0, 2, 500),  # spell 999 has no SpellName row
            ],
        )
        conn.commit()
    finally:
        conn.close()


def make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE items (
                id INTEGER PRIMARY KEY, name TEXT, quest_ids TEXT,
                source TEXT NOT NULL, source_commit TEXT NOT NULL,
                target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
            CREATE TABLE import_meta (
                key TEXT PRIMARY KEY, value TEXT,
                source TEXT NOT NULL, source_commit TEXT NOT NULL,
                target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
            """
        )
        for key, value in (
            ("source_commit", COMMIT),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", RETRIEVED),
        ):
            conn.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *PROV))
        conn.executemany(
            "INSERT INTO items VALUES (?,?,?, ?,?,?,?)",
            [
                (301, "World Robe", "[]", *PROV),
                (302, "World Hat", "[]", *PROV),
                (303, "World Staff", "[]", *PROV),
                (101, "World Name For Helm", "[]", *PROV),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def _maybe_json(body: str) -> dict:
    try:
        data = json.loads(body) if body else {}
    except json.JSONDecodeError:
        return {}
    return data if isinstance(data, dict) else {}


class ItemSetServeMixin:
    world_db_arg: str | None = "default-world"

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers: list = []
        self.httpd = None
        self.port = 0
        if self.world_db_arg == "default-world":
            self.httpd, self.port = self._start(world_db=self.world)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, world_db=None, db=None):
        httpd = make_server(
            db or self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=world_db,
        )
        thread = threading.Thread(target=httpd.serve_forever, daemon=True)
        thread.start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, path: str, port: int | None = None) -> tuple[int, dict, str]:
        url = f"http://127.0.0.1:{port or self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                body = resp.read().decode()
                return resp.status, _maybe_json(body), body
        except urllib.error.HTTPError as exc:
            body = exc.read().decode()
            exc.close()
            return exc.code, _maybe_json(body), body


class ItemSetApiTests(ItemSetServeMixin, unittest.TestCase):
    def test_fully_sparse_named_set_available(self):
        status, data, _ = self._get("/api/v1/item-sets/1")
        self.assertEqual(status, 200)
        self.assertEqual(data["kind"], "item_set")
        self.assertEqual(data["id"], 1)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["missing"], [])
        self.assertEqual(data["gaps"], [])
        f = data["fields"]
        self.assertEqual(f["name"], "Synthetic Gladiator")
        self.assertEqual(f["members"], [
            {"id": 101, "name": "Synthetic Helm", "name_source": "client:ItemSparse.Display_lang"},
            {"id": 102, "name": "Synthetic Chest", "name_source": "client:ItemSparse.Display_lang"},
            {"id": 103, "name": "Synthetic Boots", "name_source": "client:ItemSparse.Display_lang"},
        ])
        self.assertEqual(f["bonuses"], [
            {"threshold": 2, "spells": [
                {"id": 1, "name": "Word of Recall (OLD)", "name_source": "client:SpellName.Name_lang"}]},
            {"threshold": 3, "spells": [
                {"id": 2, "name": "Spark", "name_source": "client:SpellName.Name_lang"}]},
        ])
        self.assertEqual(data["provenance"]["bonuses"]["status"], "available")
        self.assertIn("client:ItemSetSpell", data["provenance"]["bonuses"]["source"])
        self.assertEqual(f["required_skill"], 0)
        self.assertEqual(f["required_skill_rank"], 0)
        self.assertEqual(set(data["provenance"]), set(schema.ITEM_SET_FIELDS))
        self.assertEqual(data["provenance"]["name"]["source"], "client:ItemSet.Name_lang")
        self.assertEqual(data["provenance"]["name"]["layer"], "client")
        self.assertEqual(data["provenance"]["name"]["build"], CLIENT_BUILD)
        self.assertEqual(data["provenance"]["required_skill"]["source"], "client:ItemSet.RequiredSkill")
        self.assertIn("client:ItemSparse.Display_lang", data["provenance"]["members"]["source"])
        self.assertIn("world:items.name", data["provenance"]["members"]["source"])
        self.assertEqual(data["layers"]["world"], "available")
        self.assertEqual(data["world"]["target_build"], TARGET_BUILD)

    def test_world_only_named_set(self):
        status, data, _ = self._get("/api/v1/item-sets/201")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["fields"]["members"], [
            {"id": 301, "name": "World Robe", "name_source": "world:items.name"},
            {"id": 302, "name": "World Hat", "name_source": "world:items.name"},
            {"id": 303, "name": "World Staff", "name_source": "world:items.name"},
        ])

    def test_unnamed_members_partial_never_guessed(self):
        status, data, _ = self._get("/api/v1/item-sets/500")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertEqual(data["fields"]["members"], [
            {"id": 401, "name": None, "name_source": None},
            {"id": 402, "name": None, "name_source": None},
        ])
        self.assertIn("members", data["missing"])
        self.assertIn("member_name_missing", data["gaps"])
        prov = data["provenance"]["members"]
        self.assertEqual(prov["status"], "not_available")
        self.assertEqual(prov["reason_code"], "member_name_missing")
        self.assertEqual(prov["reason"], MEMBER_NAME_MISSING_REASON)
        self.assertEqual(data["fields"]["bonuses"], [
            {"threshold": 2, "spells": [
                {"id": 999, "name": None, "name_source": None}]},
        ])
        self.assertIn("bonuses", data["missing"])
        self.assertIn("bonus_spell_name_missing", data["gaps"])
        self.assertEqual(data["provenance"]["bonuses"]["reason_code"], "bonus_spell_name_missing")
        self.assertEqual(data["fields"]["required_skill"], 42)
        self.assertEqual(data["fields"]["required_skill_rank"], 7)

    def test_mixed_members_partial(self):
        status, data, _ = self._get("/api/v1/item-sets/700")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertEqual(data["fields"]["members"][0]["name"], "Synthetic Helm")
        self.assertIsNone(data["fields"]["members"][1]["name"])
        self.assertIn("member_name_missing", data["gaps"])

    def test_zero_slot_set(self):
        status, data, _ = self._get("/api/v1/item-sets/600")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["members"], [])
        self.assertEqual(data["availability"], "partial")
        self.assertIn("members", data["missing"])
        self.assertIn("members_not_recorded", data["gaps"])
        self.assertEqual(
            data["provenance"]["members"]["reason"],
            "This set lists no member items in the client ItemSet table.",
        )
        self.assertEqual(data["fields"]["bonuses"], [])
        self.assertIn("bonuses", data["missing"])
        self.assertIn("bonuses_not_recorded", data["gaps"])
        self.assertEqual(data["provenance"]["bonuses"]["reason_code"], "bonuses_not_recorded")

    def test_unknown_and_invalid_ids(self):
        status, data, _ = self._get("/api/v1/item-sets/999999")
        self.assertEqual(status, 404)
        self.assertEqual(data["kind"], "item_set")
        self.assertEqual(data["availability"], "not_available")
        self.assertEqual(data["missing"], ["record"])
        self.assertEqual(data["gaps"], ["item_set_not_found"])
        for path in ("/api/v1/item-sets/abc", "/api/v1/item-sets/0", "/api/v1/item-sets/-3"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data["error"], "invalid_id", path)
        huge = "99999999999999999999"
        for path in (f"/api/v1/item-sets/{huge}", f"/item-sets/{huge}"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data, {"error": "invalid_id"}, path)

    def test_no_world_db_serves_client_only_partial(self):
        _, port = self._start(world_db=None)
        status, data, _ = self._get("/api/v1/item-sets/1", port=port)
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["layers"]["world"], "not_available")
        self.assertNotIn("world", data)
        status, data, _ = self._get("/api/v1/item-sets/201", port=port)
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertIn("member_name_missing", data["gaps"])
        self.assertTrue(all(m["name"] is None for m in data["fields"]["members"]))

    def test_search_finds_item_set(self):
        # This fixture's world DB has no quests/npcs/objects tables, so
        # search is exercised on the client-only server (the handler
        # would 503 on the world branch regardless of item sets).
        _, port = self._start(world_db=None)
        status, data, _ = self._get("/api/v1/search?q=Synthetic%20Regalia", port=port)
        self.assertEqual(status, 200)
        hits = [r for r in data["results"] if r["kind"] == "item_set"]
        self.assertEqual(len(hits), 1)
        self.assertEqual(hits[0]["id"], 201)
        self.assertEqual(hits[0]["name"], "Synthetic Regalia")
        self.assertEqual(hits[0]["path"], "/item-sets/201")
        self.assertGreaterEqual(data["total"], 1)

    def test_openapi_item_set_record_validates(self):
        if yaml is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        from test_openapi_contract import validate_schema
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        components = spec["components"]["schemas"]
        self.assertIn("/api/v1/item-sets/{itemSetId}", spec["paths"])
        responses = spec["paths"]["/api/v1/item-sets/{itemSetId}"]["get"]["responses"]
        self.assertEqual(set(responses), {"200", "400", "404", "503"})
        self.assertIn("ItemSetRecord", components)
        self.assertIn("ItemSetMember", components)
        for path, expected in (
            ("/api/v1/item-sets/1", 200),
            ("/api/v1/item-sets/500", 200),
            ("/api/v1/item-sets/600", 200),
            ("/api/v1/item-sets/999999", 404),
        ):
            status, data, _ = self._get(path)
            self.assertEqual(status, expected, path)
            validate_schema(data, "ItemSetRecord", components)


class ItemSetHtmlTests(ItemSetServeMixin, unittest.TestCase):
    def test_named_set_page(self):
        status, _, body = self._get("/item-sets/1")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Gladiator</h1>", body)
        self.assertIn('<span class="fl">ID</span><span class="fv">1</span>', body)
        self.assertLess(body.index('<span class="fl">ID</span>'), body.index("<details>"))
        self.assertIn('<p class="badge good">AVAILABLE</p>', body)
        self.assertIn('<a href="/items/101">Synthetic Helm</a>', body)
        self.assertIn('<a href="/items/102">Synthetic Chest</a>', body)
        self.assertIn('<a class="t" href="/api/v1/item-sets/1">JSON</a>', body)
        self.assertIn("<details><summary>Where this came from</summary>", body)
        inside = body.split("<details", 1)[1]
        self.assertIn("client:ItemSet.Name_lang", inside)
        self.assertIn("client:ItemSparse.Display_lang", inside)
        self.assertIn("world:items.name", inside)
        # world pin note footer after the disclosure
        self.assertGreater(body.index('class="record-provenance"'), body.index("</details>"))
        for needle in (TARGET_BUILD, CLIENT_BUILD, "QuestieDB", "IDs are not adjusted"):
            self.assertIn(needle, body.split('class="record-provenance"', 1)[1])
        # per-threshold bonuses from ItemSetSpell, spell names resolved
        self.assertIn("<h2>Set bonuses</h2>", body)
        self.assertIn("(2) Set:", body)
        self.assertIn('<a href="/spells/1">Word of Recall (OLD)</a>', body)
        self.assertIn("(3) Set:", body)
        self.assertIn('<a href="/spells/2">Spark</a>', body)
        self.assertIn("client:ItemSetSpell", body.split("<details", 1)[1])

    def test_unnamed_set_page_shows_ids_not_guessed_names(self):
        status, _, body = self._get("/item-sets/500")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Unnamed</h1>", body)
        self.assertIn('<p class="badge warn">PARTIAL</p>', body)
        self.assertIn("member names not available in this export", body)
        self.assertIn(MEMBER_NAME_MISSING_REASON, body)
        self.assertIn('<a href="/items/401">401</a>', body)
        self.assertIn('<a href="/items/402">402</a>', body)
        self.assertIn("42", body)  # required skill value shown

    def test_zero_slot_page(self):
        status, _, body = self._get("/item-sets/600")
        self.assertEqual(status, 200)
        self.assertIn("no member items listed", body)
        self.assertIn("This set lists no member items in the client ItemSet table.", body)

    def test_unknown_and_invalid_html(self):
        status, _, body = self._get("/item-sets/999999")
        self.assertEqual(status, 404)
        self.assertIn("No item-set record with ID 999999", body)
        for path in ("/item-sets/abc", "/item-sets/0"):
            status, _, _ = self._get(path)
            self.assertEqual(status, 400, path)

    def test_item_page_links_to_set(self):
        status, _, body = self._get("/items/101")
        self.assertEqual(status, 200)
        self.assertIn('<a href="/item-sets/1">Synthetic Gladiator</a>', body)
        # item 101 is also in Synthetic Mixed (700)
        self.assertIn('<a href="/item-sets/700">Synthetic Mixed</a>', body)

    def test_item_sets_index(self):
        status, _, body = self._get("/item-sets")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Item sets</h1>", body)
        self.assertIn('<a href="/item-sets/201">Synthetic Regalia</a>', body)
        self.assertIn("(3 member items)", body)
        self.assertIn("client:ItemSet.Name_lang", body)

    def test_unnamed_bonus_spell_shown_honestly(self):
        status, _, body = self._get("/item-sets/500")
        self.assertEqual(status, 200)
        self.assertIn("(2) Set:", body)
        self.assertIn("name not available in this export", body)
        self.assertIn("999", body)

    def test_no_bonuses_page_shows_not_available(self):
        status, _, body = self._get("/item-sets/600")
        self.assertEqual(status, 200)
        self.assertIn("No set-bonus spells are recorded", body)

    def test_css_floor(self):
        status, _, body = self._get("/item-sets/500")
        self.assertEqual(status, 200)
        sizes = re.findall(r"font-size:\s*([0-9.]+)(rem|px|em)", body)
        self.assertTrue(sizes)
        for value, unit in sizes:
            px = float(value) * (16 if unit in ("rem", "em") else 1)
            self.assertGreaterEqual(px, 11, f"font-size {value}{unit}")


if __name__ == "__main__":
    unittest.main()
