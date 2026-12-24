"""Quest detail (world layer) tests on synthetic client+world fixtures.

No QuestieDB rows and no real export data: hand-written miniatures shaped
like the spike sqlite (toolkit/notthott/world_questie.SCHEMA_STATEMENTS) and
the make_db client fixture, covering docs/evidence/QUEST-SLICE-BRIEF.md acceptance
A1/A2 (quest rows), B1-B4, C1-C10 and G1-G5 (quest rows), H1/H2/H4.
NPC/object/search are part 2 and deliberately not exercised here.
"""

from __future__ import annotations

import json
import re
import shutil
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
from notthott import schema as _schema  # noqa: E402
from notthott import server as _server  # noqa: E402
from notthott.server import make_server  # noqa: E402

COMMIT = "0123456789abcdef0123456789abcdef01234567"
SHORT = COMMIT[:8]
TARGET_BUILD = "1.60.1.69893"
RETRIEVED = "2026-12-22T00:00:00+00:00"
CLIENT_BUILD = "1.60.1.71542"

# Column identifiers copied verbatim from the spike sqlite schema.
WORLD_SCHEMA = """
CREATE TABLE quests (
    id INTEGER PRIMARY KEY, title TEXT, level INTEGER, zone INTEGER,
    objective_text TEXT, description TEXT, starts TEXT, ends TEXT,
    giver_npcs TEXT, finisher_npcs TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE npcs (
    id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
    level TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE objects (
    id INTEGER PRIMARY KEY, name TEXT, zone INTEGER, spawns TEXT,
    quest_ids TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE items (
    id INTEGER PRIMARY KEY, name TEXT, quest_ids TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE quest_relations (
    quest_id INTEGER NOT NULL, relation_type TEXT NOT NULL,
    related_quest_id INTEGER NOT NULL,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL,
    PRIMARY KEY (quest_id, relation_type, related_quest_id));
CREATE TABLE import_meta (
    key TEXT PRIMARY KEY, value TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
CREATE TABLE skipped_rows (
    table_name TEXT NOT NULL, entity_id INTEGER, error TEXT NOT NULL,
    snippet TEXT,
    source TEXT NOT NULL, source_commit TEXT NOT NULL, target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL);
"""

PROV = ("world:questie", COMMIT, TARGET_BUILD, RETRIEVED)


def _maybe_json(body: str) -> dict:
    try:
        data = json.loads(body) if body else {}
    except json.JSONDecodeError:
        return {}
    return data if isinstance(data, dict) else {}


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute(
            "CREATE TABLE QuestV2 (ID INTEGER, UniqueBitFlag INTEGER, UiQuestDetailsThemeID INTEGER)"
        )
        conn.executemany(
            "INSERT INTO QuestV2 VALUES (?, 0, 0)",
            [(9001,), (9002,), (9004,), (9005,), (9006,), (9009,)],
        )
        # Synthetic client zone tables (column names verbatim from the real
        # export). ID 331 is deliberately absent: unresolved-zone fixture.
        conn.execute("CREATE TABLE AreaTable (ID INTEGER, ZoneName TEXT, AreaName_lang TEXT)")
        conn.executemany(
            "INSERT INTO AreaTable VALUES (?, ?, ?)",
            [
                (10, "Testwood", "Testwood"),
                (12, "Test Vale", "Test Vale"),
                (33, "Testshire", "Testshire"),
                (40, "Test Peaks", "Test Peaks"),
                (44, "Test Redridge", "Test Redridge"),
            ],
        )
        conn.execute("CREATE TABLE QuestSort (ID INTEGER, SortName_lang TEXT)")
        conn.executemany("INSERT INTO QuestSort VALUES (?, ?)", [(5, "Test Sort")])
        # Synthetic client faction names (column names verbatim from the
        # real export); 67 is the v2 reputation fixture faction.
        conn.execute("CREATE TABLE Faction (ID INTEGER, Name_lang TEXT)")
        conn.executemany("INSERT INTO Faction VALUES (?, ?)",
                         [(67, "Synthetic Faction")])
        conn.commit()
    finally:
        conn.close()


def make_world_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(WORLD_SCHEMA)
        for key, value in (
            ("source_commit", COMMIT),
            ("target_build", TARGET_BUILD),
            ("retrieved_at", RETRIEVED),
        ):
            conn.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *PROV))
        quests = [
            # id, title, level, zone, objective, description, starts, ends, givers, finishers
            (9001, "Synthetic Quest", 20, 10, "Do the synthetic thing.", "Do the synthetic thing.",
             "[[111]]", "[[222]]", "[111]", "[222]"),
            (9002, "No Objective Quest", 30, 331, None, None,
             "[[111]]", "[[222]]", "[111]", "[222]"),
            (9003, "Zone Missing Quest", -1, None, None, None,
             "[[111]]", "[[111]]", "[111]", "[111]"),
            (9004, "No Giver Quest", 51, 33, "Bring the synthetic thing somewhere.", "Bring the synthetic thing somewhere.",
             None, None, "[]", "[]"),
            (9006, "Object Start Quest", 10, 12, "Search the synthetic village.",
             "Search the synthetic village.",
             "[null, [555], [777]]", "[null, [556], null]", "[]", "[]"),
            (9007, "World Only Quest", 15, 40, "Bring synthetic hops to the brewer.",
             "Bring synthetic hops to the brewer.",
             "[[111]]", "[[222]]", "[111]", "[222]"),
            (9008, "Unresolved Relation Quest", 5, 9, "Slay the synthetic rat.",
             "Slay the synthetic rat.", "[[111]]", "[[222]]", "[111]", "[222]"),
            (9009, "Sort Zone Quest", 7, -5, "Sort the synthetic things.",
             "Sort the synthetic things.", "[[111]]", "[[222]]", "[111]", "[222]"),
        ]
        conn.executemany(
            "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?)",
            [(*q, *PROV) for q in quests],
        )
        conn.executemany(
            "INSERT INTO npcs VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (111, "Synthetic Giver", 10, '{"10": [[1.5, 2.5]]}', "20", *PROV),
                (222, "Synthetic Finisher", 10, '{"10": [[3.5, 4.5]]}', "21", *PROV),
            ],
        )
        conn.executemany(
            "INSERT INTO objects VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (555, "Synthetic Object", 12, '{"12": [[9.5, 8.5]]}', "[9006]", *PROV),
                (556, "Other Object", 12, '{"12": [[9.5, 8.5]]}', "[9006]", *PROV),
            ],
        )
        conn.executemany(
            "INSERT INTO items VALUES (?,?,?, ?,?,?,?)",
            [
                (777, "Synthetic Item", "[9001, 9006]", *PROV),
                (778, "Linked Only Item", "[9001]", *PROV),
            ],
        )
        conn.executemany(
            "INSERT INTO quest_relations VALUES (?,?,?, ?,?,?,?)",
            [
                (9001, "next_in_chain", 9007, *PROV),
                (9001, "pre_quest_single", 9002, *PROV),
                (9008, "child_quest", 99999, *PROV),
            ],
        )
        conn.commit()
    finally:
        conn.close()


def make_world_db_v2(path: str) -> None:
    """v1 synthetic world DB upgraded in place to the v2 schema (synthetic)."""
    make_world_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute("ALTER TABLE quests ADD COLUMN objectives_text_lines TEXT")
        conn.execute("ALTER TABLE quests ADD COLUMN objectives TEXT")
        conn.execute("ALTER TABLE quests ADD COLUMN reputation_reward TEXT")
        conn.execute("ALTER TABLE quests ADD COLUMN source_item_id INTEGER")
        conn.execute("ALTER TABLE quests ADD COLUMN required_source_items TEXT")
        for table in ("quest_rewards", "related_quests_items", "start_items"):
            conn.execute(
                f"CREATE TABLE {table} (item_id INTEGER NOT NULL, quest_id INTEGER NOT NULL,"
                " source TEXT NOT NULL, source_commit TEXT NOT NULL,"
                " target_build TEXT NOT NULL, retrieved_at TEXT NOT NULL,"
                " PRIMARY KEY (quest_id, item_id))"
            )
        conn.executemany(
            "INSERT INTO quest_rewards VALUES (?, ?, ?, ?, ?, ?)",
            [(777, 9001, *PROV), (778, 9001, *PROV)],
        )
        conn.executemany(
            "INSERT INTO related_quests_items VALUES (?, ?, ?, ?, ?, ?)",
            [(778, 9001, *PROV)],
        )
        conn.executemany(
            "INSERT INTO start_items VALUES (?, ?, ?, ?, ?, ?)",
            [(777, 9006, *PROV)],
        )
        conn.execute(
            "UPDATE quests SET objectives_text_lines = ?, objectives = ?,"
            " reputation_reward = ?, source_item_id = ?, required_source_items = ?"
            " WHERE id = 9001",
            (json.dumps(["Do the synthetic thing.", "Then report back."]),
             "[[[111]]]", "[[67, 25]]", 777, "[778]"),
        )
        # 9002 keeps a NULL joined objective_text but gains lines (synthetic
        # edge: lines present, joined text absent); objective_text_missing stays.
        conn.execute(
            "UPDATE quests SET objectives_text_lines = ? WHERE id = 9002",
            (json.dumps(["Lines without joined objective text."]),),
        )
        # 9003 stores an empty lines list: no lines recorded, reported null.
        conn.execute(
            "UPDATE quests SET objectives_text_lines = ? WHERE id = 9003",
            ("[]",),
        )
        conn.commit()
    finally:
        conn.close()


def world_reason(code: str) -> str:
    return {
        "world_row_missing": f"Not in the QuestieDB world import at commit {SHORT}; corrections are not applied in this import.",
        "objective_text_missing": f"QuestieDB's raw Forever entry at commit {SHORT} has no objectives text; corrections are not applied in this import.",
        "zone_id_missing": "The QuestieDB entry has no zone or sort ID.",
        "giver_not_recorded": "No creature, object, or item is recorded as starting this quest in the QuestieDB import.",
        "finisher_not_recorded": "No creature or object is recorded as finishing this quest in the QuestieDB import.",
        "rewards_not_in_export": "Rewards are not available: the client export has no per-quest reward rows, and the QuestieDB import does not distinguish reward items from related or starting items.",
        "zone_name_not_resolved": "Zone names are not resolved in this release; the zone is shown as its raw ID.",
        "linked_items_untyped": "QuestieDB links items to quests as rewards, related items, or starting items; the import does not distinguish them.",
    }[code]


class QuestServeMixin:
    world_db_arg: str | None = None  # overridden per class
    world_builder = None  # overridden by v2 fixtures

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        (self.world_builder or make_world_db)(self.world)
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


class QuestApiTests(QuestServeMixin, unittest.TestCase):
    world_db_arg = "default-world"

    # --- A1/B1 envelope, C1 full record ---
    def test_full_quest_record(self):
        status, data, _ = self._get("/api/v1/quests/9001")
        self.assertEqual(status, 200)
        for key in ("kind", "id", "build", "hotfix", "exported_at", "world",
                    "layers", "availability", "fields", "missing", "provenance", "gaps"):
            self.assertIn(key, data, key)
        self.assertEqual(data["kind"], "quest")
        self.assertEqual(data["id"], 9001)
        self.assertEqual(data["build"]["version"], CLIENT_BUILD)
        self.assertEqual(data["world"]["source"], "world:questie")
        self.assertEqual(data["world"]["source_commit"], COMMIT)
        self.assertEqual(data["world"]["target_build"], TARGET_BUILD)
        self.assertEqual(data["world"]["retrieved_at"], RETRIEVED)
        self.assertTrue(data["world"]["pin_mismatch"])
        self.assertIn(TARGET_BUILD, data["world"]["pin_note"])
        self.assertIn(CLIENT_BUILD, data["world"]["pin_note"])
        self.assertIn("IDs are not adjusted", data["world"]["pin_note"])

        f = data["fields"]
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["missing"], [])
        self.assertEqual(f["title"], "Synthetic Quest")
        self.assertEqual(f["level"], 20)
        self.assertEqual(f["zone_id"], 10)
        self.assertEqual(f["zone_kind"], "area")
        self.assertEqual(f["zone_name"], "Testwood")
        self.assertEqual(f["zone_name_source"], "client:AreaTable.AreaName_lang")
        self.assertEqual(f["objective_text"], "Do the synthetic thing.")
        self.assertEqual(f["description"], "Do the synthetic thing.")
        self.assertEqual(f["givers"], {"npcs": [{"id": 111, "name": "Synthetic Giver"}], "objects": [], "items": []})
        self.assertEqual(f["finishers"], {"npcs": [{"id": 222, "name": "Synthetic Finisher"}], "objects": [], "items": []})
        self.assertEqual(f["related_quests"], [
            {"relation_type": "next_in_chain", "id": 9007, "title": "World Only Quest"},
            {"relation_type": "pre_quest_single", "id": 9002, "title": "No Objective Quest"},
        ])
        self.assertEqual(f["linked_items"], [
            {"id": 777, "name": "Synthetic Item"},
            {"id": 778, "name": "Linked Only Item"},
        ])
        self.assertIsNone(f["rewards"])
        self.assertTrue(f["in_client_questv2"])
        for v2_field in ("objectives_text_lines", "related_quest_items",
                         "start_items", "reputation_reward",
                         "reputation_reward_named", "source_item_id",
                         "source_item", "required_source_items",
                         "required_source_items_named"):
            self.assertNotIn(v2_field, f, v2_field)
            self.assertNotIn(v2_field, data["provenance"], v2_field)
        self.assertNotIn("zone_name_not_resolved", data["gaps"])
        self.assertIn("rewards_not_in_export", data["gaps"])
        self.assertIn("linked_items_untyped", data["gaps"])
        self.assertNotIn("rewards", data["missing"])

        # B2: every field has provenance with layer-appropriate build.
        self.assertEqual(set(data["provenance"]), set(f))
        for name, prov in data["provenance"].items():
            self.assertIn(prov["layer"], ("client", "world", "derived"), name)
            self.assertTrue(prov["source"], name)
            self.assertIn(prov["status"], ("available", "not_available"), name)
            if prov["layer"] == "world":
                self.assertEqual(prov["build"], TARGET_BUILD, name)
            elif prov["layer"] == "client":
                self.assertEqual(prov["build"], CLIENT_BUILD, name)
            else:
                self.assertIsNone(prov["build"], name)
            if prov["status"] == "not_available":
                self.assertTrue(prov["reason_code"], name)
                self.assertTrue(prov["reason"], name)
        self.assertEqual(data["provenance"]["title"]["source"], "world:questie quests.title")
        for zn_field in ("zone_name", "zone_name_source"):
            zn_prov = data["provenance"][zn_field]
            self.assertEqual(zn_prov["layer"], "client", zn_field)
            self.assertEqual(zn_prov["build"], CLIENT_BUILD, zn_field)
            self.assertEqual(zn_prov["status"], "available", zn_field)
            self.assertEqual(zn_prov["source"], "client:AreaTable.AreaName_lang", zn_field)
        self.assertEqual(data["provenance"]["rewards"]["reason_code"], "rewards_not_in_export")
        self.assertEqual(data["provenance"]["rewards"]["reason"], world_reason("rewards_not_in_export"))
        self.assertEqual(data["layers"]["world"], "available")
        self.assertEqual(data["layers"]["client"], "available")

    def test_object_and_item_givers_and_finishers(self):
        status, data, _ = self._get("/api/v1/quests/9006")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["fields"]["givers"]["objects"], [{"id": 555, "name": "Synthetic Object"}])
        self.assertEqual(data["fields"]["givers"]["items"], [{"id": 777, "name": "Synthetic Item"}])
        self.assertEqual(data["fields"]["finishers"]["objects"], [{"id": 556, "name": "Other Object"}])
        self.assertEqual(data["fields"]["finishers"]["items"], [])

    def test_objective_missing_partial(self):
        status, data, _ = self._get("/api/v1/quests/9002")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertIn("objective_text", data["missing"])
        self.assertIsNone(data["fields"]["objective_text"])
        self.assertIsNone(data["fields"]["description"])
        prov = data["provenance"]["objective_text"]
        self.assertEqual(prov["status"], "not_available")
        self.assertEqual(prov["reason_code"], "objective_text_missing")
        self.assertEqual(prov["reason"], world_reason("objective_text_missing"))
        self.assertTrue(data["fields"]["in_client_questv2"])

    def test_zone_and_objective_missing_world_only(self):
        status, data, _ = self._get("/api/v1/quests/9003")
        self.assertEqual(status, 200)
        f = data["fields"]
        self.assertIsNone(f["zone_id"])
        self.assertIsNone(f["zone_kind"])
        self.assertIsNone(f["zone_name"])
        self.assertIsNone(f["zone_name_source"])
        self.assertEqual(data["provenance"]["zone_name"]["reason_code"], "zone_id_missing")
        self.assertEqual(data["provenance"]["zone_name"]["layer"], "client")
        self.assertEqual(data["provenance"]["zone_name"]["build"], CLIENT_BUILD)
        self.assertIsNone(f["objective_text"])
        self.assertEqual(f["level"], -1)
        self.assertFalse(f["in_client_questv2"])
        self.assertIn("zone_id", data["missing"])
        self.assertIn("objective_text", data["missing"])
        self.assertEqual(data["provenance"]["zone_id"]["reason_code"], "zone_id_missing")
        self.assertEqual(data["provenance"]["zone_id"]["reason"], world_reason("zone_id_missing"))
        self.assertEqual(data["provenance"]["objective_text"]["reason_code"], "objective_text_missing")
        self.assertIn("not_in_client_questv2", data["gaps"])
        self.assertEqual(data["availability"], "partial")
        self.assertNotIn("zone_name_not_resolved", data["gaps"])

    def test_sort_zone_resolves_via_questsort(self):
        status, data, _ = self._get("/api/v1/quests/9009")
        self.assertEqual(status, 200)
        f = data["fields"]
        self.assertEqual(f["zone_id"], -5)
        self.assertEqual(f["zone_kind"], "quest_sort")
        self.assertEqual(f["zone_name"], "Test Sort")
        self.assertEqual(f["zone_name_source"], "client:QuestSort.SortName_lang")
        self.assertNotIn("zone_name_not_resolved", data["gaps"])
        prov = data["provenance"]["zone_name"]
        self.assertEqual((prov["layer"], prov["build"], prov["status"]),
                         ("client", CLIENT_BUILD, "available"))
        _, _, body = self._get("/quests/9009")
        self.assertIn("Zone: Test Sort (ID -5)", body)
        self.assertIn("name from the client QuestSort", body)
        self.assertIn("in Test Sort (ID -5)", body)

    def test_unresolved_zone_keeps_caveat(self):
        status, data, _ = self._get("/api/v1/quests/9002")
        self.assertEqual(status, 200)
        f = data["fields"]
        self.assertEqual(f["zone_id"], 331)
        self.assertIsNone(f["zone_name"])
        self.assertIsNone(f["zone_name_source"])
        self.assertIn("zone_name_not_resolved", data["gaps"])
        prov = data["provenance"]["zone_name"]
        self.assertEqual(prov["status"], "not_available")
        self.assertEqual(prov["reason_code"], "zone_name_not_resolved")
        self.assertEqual(prov["reason"], world_reason("zone_name_not_resolved"))
        self.assertEqual(prov["layer"], "client")
        _, _, body = self._get("/quests/9002")
        self.assertIn("331 — " + world_reason("zone_name_not_resolved"), body)

    def test_no_giver_no_finisher(self):
        status, data, _ = self._get("/api/v1/quests/9004")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["givers"], {"npcs": [], "objects": [], "items": []})
        self.assertEqual(data["fields"]["finishers"], {"npcs": [], "objects": [], "items": []})
        self.assertIn("givers", data["missing"])
        self.assertIn("finishers", data["missing"])
        self.assertEqual(data["provenance"]["givers"]["reason_code"], "giver_not_recorded")
        self.assertEqual(data["provenance"]["givers"]["reason"], world_reason("giver_not_recorded"))
        self.assertEqual(data["provenance"]["finishers"]["reason_code"], "finisher_not_recorded")
        self.assertEqual(data["provenance"]["finishers"]["reason"], world_reason("finisher_not_recorded"))
        self.assertEqual(data["availability"], "partial")

    def test_world_only_available_not_in_client(self):
        status, data, _ = self._get("/api/v1/quests/9007")
        self.assertEqual(status, 200)
        self.assertFalse(data["fields"]["in_client_questv2"])
        self.assertEqual(data["provenance"]["in_client_questv2"]["layer"], "client")
        self.assertEqual(data["provenance"]["in_client_questv2"]["build"], CLIENT_BUILD)
        self.assertEqual(data["provenance"]["in_client_questv2"]["status"], "available")
        self.assertIn("not_in_client_questv2", data["gaps"])
        self.assertEqual(data["availability"], "available")

    def test_client_only_partial(self):
        status, data, _ = self._get("/api/v1/quests/9005")
        self.assertEqual(status, 200)
        self.assertEqual(data["availability"], "partial")
        self.assertEqual(data["layers"]["world"], "not_available")
        for name in ("title", "level", "zone_id", "objective_text"):
            self.assertIsNone(data["fields"][name], name)
            self.assertEqual(data["provenance"][name]["reason_code"], "world_row_missing", name)
            self.assertEqual(data["provenance"][name]["reason"], world_reason("world_row_missing"), name)
        self.assertIsNone(data["fields"]["zone_name"])
        self.assertIsNone(data["fields"]["zone_name_source"])
        self.assertEqual(data["provenance"]["zone_name"]["reason_code"], "world_row_missing")
        self.assertEqual(data["provenance"]["zone_name_source"]["reason_code"], "world_row_missing")
        self.assertEqual(data["fields"]["givers"], {"npcs": [], "objects": [], "items": []})
        self.assertEqual(data["fields"]["related_quests"], [])
        self.assertEqual(data["fields"]["linked_items"], [])
        self.assertIsNone(data["fields"]["rewards"])
        self.assertTrue(data["fields"]["in_client_questv2"])
        for name in ("title", "level", "zone_id", "objective_text", "givers", "finishers"):
            self.assertIn(name, data["missing"], name)
        self.assertIn("world_row_missing", data["gaps"])

    def test_unresolved_related_title_is_null(self):
        status, data, _ = self._get("/api/v1/quests/9008")
        self.assertEqual(status, 200)
        self.assertEqual(
            data["fields"]["related_quests"],
            [{"relation_type": "child_quest", "id": 99999, "title": None}],
        )

    def test_unknown_and_invalid_ids(self):
        status, data, _ = self._get("/api/v1/quests/999999")
        self.assertEqual(status, 404)
        self.assertEqual(data["availability"], "not_available")
        self.assertEqual(data["missing"], ["record"])
        self.assertEqual(data["gaps"], ["quest_not_found"])
        self.assertEqual(data["kind"], "quest")
        for path in ("/api/v1/quests/abc", "/api/v1/quests/0", "/api/v1/quests/-3"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data["error"], "invalid_id", path)
        # A 20-digit id overflows sqlite's int64 bind; it must be a clean
        # 400 JSON, never a dropped connection (API and HTML routes alike).
        huge = "99999999999999999999"
        for path in (f"/api/v1/quests/{huge}", f"/api/v1/npcs/{huge}",
                     f"/api/v1/objects/{huge}", f"/api/v1/items/{huge}",
                     f"/api/v1/spells/{huge}", f"/quests/{huge}",
                     f"/npcs/{huge}", f"/objects/{huge}",
                     f"/items/{huge}", f"/spells/{huge}", f"/zones/{huge}"):
            status, data, _ = self._get(path)
            self.assertEqual(status, 400, path)
            self.assertEqual(data, {"error": "invalid_id"}, path)

    def test_no_world_db_is_503(self):
        _, port = self._start(world_db=None)
        status, data, _ = self._get("/api/v1/quests/9001", port=port)
        self.assertEqual(status, 503)
        self.assertEqual(data, {"error": "world_unavailable"})
        status, _, body = self._get("/quests/9001", port=port)
        self.assertEqual(status, 503)
        self.assertIn("world_unavailable", body)
        # Existing search still works without a world DB (unchanged behaviour).
        status, data, _ = self._get("/api/v1/search?q=Worn", port=port)
        self.assertEqual(status, 200)
        self.assertTrue(data["total"] >= 1)

    def test_missing_world_file_is_503_and_not_created(self):
        missing = str(Path(self.tmp.name) / "nope.sqlite")
        _, port = self._start(world_db=missing)
        status, data, _ = self._get("/api/v1/quests/9001", port=port)
        self.assertEqual(status, 503)
        self.assertEqual(data, {"error": "world_unavailable"})
        self.assertFalse(Path(missing).exists())

    def test_mutated_import_meta_changes_world_block(self):
        alt = str(Path(self.tmp.name) / "world-alt.sqlite")
        shutil.copy(self.world, alt)
        conn = sqlite3.connect(alt)
        conn.execute(
            "UPDATE import_meta SET value='9.9.9', target_build='9.9.9' WHERE key='target_build'"
        )
        conn.execute(
            "UPDATE import_meta SET target_build='9.9.9', source_commit='ffffffffffffffffffffffffffffffffffffffff'"
        )
        conn.execute(
            "UPDATE import_meta SET value='ffffffffffffffffffffffffffffffffffffffff' WHERE key='source_commit'"
        )
        conn.commit()
        conn.close()
        _, port = self._start(world_db=alt)
        status, data, _ = self._get("/api/v1/quests/9001", port=port)
        self.assertEqual(status, 200)
        self.assertEqual(data["world"]["target_build"], "9.9.9")
        self.assertEqual(data["world"]["source_commit"], "ffffffffffffffffffffffffffffffffffffffff")
        self.assertEqual(data["provenance"]["title"]["build"], "9.9.9")
        self.assertIn("9.9.9", data["world"]["pin_note"])
        # 9.9.9 vs the client build do not share a build line: the note must
        # not claim they are on the same line (A3, computed not hard-coded).
        self.assertNotIn("same 9.9.9 line", data["world"]["pin_note"])
        self.assertNotIn("same 1.60.1 line", data["world"]["pin_note"])
        self.assertIn("different build line", data["world"]["pin_note"])

    def test_equal_builds_no_pin_mismatch(self):
        alt = str(Path(self.tmp.name) / "world-equal.sqlite")
        shutil.copy(self.world, alt)
        conn = sqlite3.connect(alt)
        conn.execute(
            "UPDATE import_meta SET value=?, target_build=? WHERE key='target_build'",
            (CLIENT_BUILD, CLIENT_BUILD),
        )
        conn.execute(
            "UPDATE import_meta SET target_build=? WHERE key != 'target_build'",
            (CLIENT_BUILD,),
        )
        conn.commit()
        conn.close()
        _, port = self._start(world_db=alt)
        status, data, _ = self._get("/api/v1/quests/9001", port=port)
        self.assertEqual(status, 200)
        self.assertFalse(data["world"]["pin_mismatch"])
        self.assertNotIn("same", data["world"]["pin_note"])

    def test_openapi_quest_record_validates(self):
        if yaml is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        from test_openapi_contract import validate_schema
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        components = spec["components"]["schemas"]
        self.assertIn("/api/v1/quests/{questId}", spec["paths"])
        quest_path = spec["paths"]["/api/v1/quests/{questId}"]["get"]["responses"]
        self.assertEqual(set(quest_path), {"200", "400", "404", "503"})
        prov = components["Provenance"]["properties"]
        self.assertIn("reason_code", prov)
        self.assertIn("reason", prov)
        self.assertIn("WorldBlock", components)
        status, data, _ = self._get("/api/v1/quests/9001")
        self.assertEqual(status, 200)
        validate_schema(data, "QuestRecord", components)
        status, data, _ = self._get("/api/v1/quests/999999")
        self.assertEqual(status, 404)
        validate_schema(data, "QuestRecord", components)


class QuestHtmlTests(QuestServeMixin, unittest.TestCase):
    world_db_arg = "default-world"

    def test_full_quest_page(self):
        status, _, body = self._get("/quests/9001")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Quest</h1>", body)
        self.assertNotIn("<h1>Quest 9001 —", body)
        # breadcrumb: parent kind is plain text (no quest list page exists)
        self.assertIn(
            '<div class="crumb">Quests<span class="sep" aria-hidden="true">›</span>Synthetic Quest</div>',
            body,
        )
        # plain-language first line before the field grid, naming the people,
        # with no raw zone ID in it (QA-05 RED-2)
        first = "Level 20 quest in Testwood (ID 10) — given by Synthetic Giver, finished by Synthetic Finisher."
        self.assertIn(f'<p class="firstline">{first}</p>', body)
        self.assertLess(body.index(first), body.index("<h2>Details</h2>"))
        firstline = body.split('<p class="firstline">', 1)[1].split("</p>", 1)[0]
        self.assertNotIn("zone 10", firstline)
        # field grid uses the ported skeleton rows; no layer chips beside labels
        self.assertIn('<div class="grid record-grid">', body)
        self.assertIn('<span class="fl">Zone</span>', body)
        self.assertNotIn('class="source-chip"', body.split("<details>", 1)[0])
        # inline links get a >=24px hit box (Details grid and, RED-07-4,
        # the Guide section); the "Search · JSON" clutter is gone
        self.assertIn(".fv a { display: inline-flex; align-items: center; min-height: 24px;", body)
        self.assertIn("#guide a, #guide button { display: inline-flex; align-items: center; min-height: 24px;", body)
        self.assertNotIn('href="/">Search</a>', body)
        self.assertIn('<a class="t" href="/api/v1/quests/9001">JSON</a>', body)
        # Density S3 (§8 ruling 4): AVAILABLE badge quiet on detail pages.
        self.assertNotIn('<p class="badge good">AVAILABLE</p>', body)
        # G1a: h1 is the title only; the record ID is visible outside the h1
        # (Details ID row) and outside the disclosure.
        self.assertIn('<span class="fl">ID</span><span class="fv">9001</span>', body)
        self.assertLess(body.index('<span class="fl">ID</span>'), body.index("<details>"))
        # pin note: INSIDE the closed "Where this came from" disclosure
        # (RED-07-1), never visible in the default reading path; both
        # builds + QuestieDB + IDs not adjusted (G1).
        self.assertNotIn(TARGET_BUILD, body.split("<h2>Details</h2>")[0])
        self.assertNotIn("record-provenance", body)
        pin_at = body.index('class="pin-note"')
        self.assertGreater(pin_at, body.index("<details>"))
        self.assertLess(pin_at, body.index("</details>"))
        pin_segment = body[pin_at:body.index("</details>")]
        for needle in (TARGET_BUILD, CLIENT_BUILD, "QuestieDB", "IDs are not adjusted"):
            self.assertIn(needle, pin_segment)
        # links
        self.assertIn('href="/npcs/111"', body)
        self.assertIn('href="/npcs/222"', body)
        self.assertIn('href="/quests/9007"', body)
        self.assertIn('href="/quests/9002"', body)
        self.assertIn('href="/items/777"', body)
        self.assertIn('href="/items/778"', body)
        # linked items labelled as such (never "Rewards" heading), caveat shown
        self.assertIn("Linked items", body)
        self.assertIn(world_reason("linked_items_untyped"), body)
        # rewards row: not available + exact reason
        self.assertIn("not available", body)
        self.assertIn(world_reason("rewards_not_in_export"), body)
        # resolved zone: name + raw ID + honest client-layer note, no caveat
        self.assertIn("Zone: Testwood (ID 10)", body)
        self.assertIn("name from the client AreaTable (the world layer records only the ID)", body)
        self.assertNotIn(world_reason("zone_name_not_resolved"), body)
        # no map / coordinates / images
        for forbidden in ("<img", "<canvas", "<svg"):
            self.assertNotIn(forbidden, body)
        # disclosure carries every field key with source/layer/build/status
        self.assertIn("<details><summary>Where this came from</summary>", body)
        inside = body.split("<details", 1)[1]
        for field_name in ("title", "level", "zone_id", "zone_kind", "zone_name", "zone_name_source", "objective_text",
                           "description", "givers", "finishers", "related_quests",
                           "linked_items", "rewards", "in_client_questv2"):
            self.assertIn(field_name, inside, field_name)
        self.assertIn("world:questie quests.title", inside)
        self.assertIn("world:questie quests.objective_text", inside)
        self.assertIn("client:QuestV2.ID", inside)
        self.assertIn("client:AreaTable.AreaName_lang", inside)
        self.assertIn("layer world", inside)
        self.assertIn(TARGET_BUILD, inside)

    def test_css_floor_and_no_forbidden_elements(self):
        status, _, body = self._get("/quests/9001")
        self.assertEqual(status, 200)
        sizes = re.findall(r"font-size:\s*([0-9.]+)(rem|px|em)", body)
        self.assertTrue(sizes)
        for value, unit in sizes:
            px = float(value) * (16 if unit in ("rem", "em") else 1)
            self.assertGreaterEqual(px, 11, f"font-size {value}{unit}")
        self.assertNotIn("0 0 ", body)  # no zero-offset chromatic glow shorthand

    def test_word_labels_at_least_12px_and_heading_wrap(self):  # G11
        status, _, body = self._get("/quests/9001")
        self.assertEqual(status, 200)
        for selector in (r"\.mpill", r"\.mode-pill", r"\.t", r"\.tab \.cnt",
                         r"\.srow \.kind", r"\.source-chip"):
            m = re.search(selector + r"\s*\{[^}]*font-size:\s*([0-9.]+)px", body)
            self.assertIsNotNone(m, selector)
            self.assertGreaterEqual(float(m.group(1)), 12, selector)
        m = re.search(r"h1\s*\{[^}]*\}", body)
        self.assertIsNotNone(m)
        self.assertIn("overflow-wrap: anywhere", m.group(0))

    def test_search_has_h1(self):  # G11: heading levels start at h1
        for path in ("/search", "/search?q=Synthetic"):
            status, _, body = self._get(path)
            self.assertEqual(status, 200, path)
            self.assertIn("<h1>Search</h1>", body, path)

    def test_objective_missing_page(self):
        status, _, body = self._get("/quests/9002")
        self.assertEqual(status, 200)
        self.assertIn('<p class="badge warn">PARTIAL</p>', body)
        self.assertIn("not available", body)
        self.assertIn(world_reason("objective_text_missing"), body)

    def test_zone_missing_page(self):
        status, _, body = self._get("/quests/9003")
        self.assertEqual(status, 200)
        self.assertIn("not available", body)
        self.assertIn(world_reason("zone_id_missing"), body)
        self.assertIn("QuestV2", body)

    def test_no_giver_finisher_page(self):
        status, _, body = self._get("/quests/9004")
        self.assertEqual(status, 200)
        self.assertIn(world_reason("giver_not_recorded"), body)
        self.assertIn(world_reason("finisher_not_recorded"), body)

    def test_client_only_page(self):
        status, _, body = self._get("/quests/9005")
        self.assertEqual(status, 200)
        self.assertIn("PARTIAL", body)
        self.assertIn("not available", body)
        self.assertIn(world_reason("world_row_missing"), body)
        self.assertIn("QuestV2", body)

    def test_world_only_page_says_not_in_questv2(self):
        status, _, body = self._get("/quests/9007")
        self.assertEqual(status, 200)
        outside = body.split("<details")[0]
        self.assertIn("not in this client export's QuestV2 table", outside)

    def test_unknown_and_invalid_html(self):
        status, _, body = self._get("/quests/999999")
        self.assertEqual(status, 404)
        self.assertIn("No quest record with ID 999999", body)
        self.assertIn('<div class="crumb"><a href="/">Home</a></div>', body)
        status, _, _ = self._get("/quests/abc")
        self.assertEqual(status, 400)
        status, _, _ = self._get("/quests/0")
        self.assertEqual(status, 400)


class QuestV2Tests(QuestServeMixin, unittest.TestCase):
    """World-layer v2 analogues of C1/C2/C4/C9 on a synthetic v2 DB."""

    world_db_arg = "default-world"
    world_builder = staticmethod(make_world_db_v2)

    def test_v2_typed_rewards_and_fields(self):
        status, data, _ = self._get("/api/v1/quests/9001")
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(set(prov), set(f))
        self.assertEqual(f["rewards"], [
            {"id": 777, "name": "Synthetic Item"},
            {"id": 778, "name": "Linked Only Item"},
        ])
        rp = prov["rewards"]
        self.assertEqual(rp["layer"], "world")
        self.assertEqual(rp["source"], "world:questie quest_rewards")
        self.assertEqual(rp["build"], TARGET_BUILD)
        self.assertEqual(rp["status"], "available")
        self.assertIn("typed links derived from QuestieDB", rp["caveat"])
        self.assertIn("not from the client export", rp["caveat"])
        self.assertNotIn("rewards_not_in_export", data["gaps"])
        # linked_items stays the untyped union, caveat + gap unchanged
        self.assertEqual(f["linked_items"], [
            {"id": 777, "name": "Synthetic Item"},
            {"id": 778, "name": "Linked Only Item"},
        ])
        self.assertIn("linked_items_untyped", data["gaps"])
        self.assertEqual(f["related_quest_items"],
                         [{"id": 778, "name": "Linked Only Item"}])
        self.assertEqual(prov["related_quest_items"]["source"],
                         "world:questie related_quests_items")
        self.assertEqual(f["start_items"], [])
        self.assertEqual(prov["start_items"]["source"], "world:questie start_items")
        self.assertEqual(f["objectives_text_lines"],
                         ["Do the synthetic thing.", "Then report back."])
        self.assertEqual(prov["objectives_text_lines"]["source"],
                         "world:questie quests.objectives_text_lines")
        self.assertEqual(prov["objectives_text_lines"]["status"], "available")
        self.assertEqual(f["reputation_reward"], [[67, 25]])
        self.assertEqual(f["reputation_reward_named"], [
            {"faction_id": 67, "faction_name": "Synthetic Faction", "amount": 25}])
        self.assertEqual(prov["reputation_reward"]["status"], "available")
        self.assertEqual(prov["reputation_reward_named"]["status"], "available")
        self.assertEqual(f["source_item_id"], 777)
        self.assertEqual(f["source_item"], {"id": 777, "name": "Synthetic Item"})
        self.assertEqual(prov["source_item"]["status"], "available")
        self.assertEqual(f["required_source_items"], [778])
        self.assertEqual(f["required_source_items_named"],
                         [{"id": 778, "name": "Linked Only Item"}])
        self.assertEqual(prov["required_source_items_named"]["status"], "available")
        self.assertEqual(data["missing"], [])

    def test_v2_objective_lines_with_null_objective_text(self):
        status, data, _ = self._get("/api/v1/quests/9002")
        self.assertEqual(status, 200)
        f = data["fields"]
        self.assertIsNone(f["objective_text"])
        self.assertEqual(f["objectives_text_lines"],
                         ["Lines without joined objective text."])
        # objective_text_missing stays: raw joined text is still NULL
        self.assertIn("objective_text", data["missing"])
        self.assertIn("objective_text_missing", data["gaps"])
        self.assertIn("even after the v2 corrections",
                      data["provenance"]["objective_text"]["reason"])

    def test_v2_empty_rewards_is_present_empty(self):
        status, data, _ = self._get("/api/v1/quests/9004")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["rewards"], [])
        self.assertEqual(data["provenance"]["rewards"]["status"], "available")
        self.assertIsNone(data["fields"]["objectives_text_lines"])
        self.assertEqual(
            data["provenance"]["objectives_text_lines"]["reason_code"],
            "objective_text_missing")
        self.assertIsNone(data["fields"]["reputation_reward"])
        self.assertEqual(
            data["provenance"]["reputation_reward"]["reason_code"],
            "reputation_reward_not_recorded")
        self.assertIsNone(data["fields"]["source_item_id"])
        self.assertNotIn("reputation_reward_not_recorded", data["gaps"])
        # stored empty lines list is reported as null, not []
        status, data3, _ = self._get("/api/v1/quests/9003")
        self.assertEqual(status, 200)
        self.assertIsNone(data3["fields"]["objectives_text_lines"])
        self.assertEqual(
            data3["provenance"]["objectives_text_lines"]["status"],
            "not_available")

    def test_v2_client_only_has_no_rewards_gap(self):
        status, data, _ = self._get("/api/v1/quests/9005")
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(set(prov), set(f))
        self.assertIsNone(f["rewards"])
        self.assertEqual(prov["rewards"]["source"], "world:questie quest_rewards")
        self.assertEqual(prov["rewards"]["reason_code"], "world_row_missing")
        self.assertEqual(f["related_quest_items"], [])
        self.assertEqual(f["start_items"], [])
        self.assertIsNone(f["objectives_text_lines"])
        self.assertIsNone(f["reputation_reward"])
        self.assertNotIn("rewards_not_in_export", data["gaps"])
        self.assertIn("world_row_missing", data["gaps"])

    def test_v2_start_items_typed(self):
        status, data, _ = self._get("/api/v1/quests/9006")
        self.assertEqual(status, 200)
        self.assertEqual(data["fields"]["start_items"],
                         [{"id": 777, "name": "Synthetic Item"}])
        self.assertEqual(data["fields"]["rewards"], [])

    def test_v2_record_validates_against_openapi(self):
        if yaml is None:
            raise unittest.SkipTest("install test extras: pip install -e './toolkit[test]'")
        from test_openapi_contract import validate_schema
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(encoding="utf-8")
        )
        status, data, _ = self._get("/api/v1/quests/9001")
        self.assertEqual(status, 200)
        validate_schema(data, "QuestRecord", spec["components"]["schemas"])

    def test_v2_quest_page(self):
        status, _, body = self._get("/quests/9001")
        self.assertEqual(status, 200)
        self.assertIn("Do the synthetic thing.", body)
        self.assertIn("Then report back.", body)
        self.assertIn("typed links derived from QuestieDB", body)
        self.assertIn("not from the client export", body)
        self.assertIn("Related quest items", body)
        self.assertIn("Start items", body)
        self.assertIn("Reputation reward", body)
        # R3: exactly one reputation row, rendered as a linked list.
        self.assertEqual(
            body.count('<span class="fl">Reputation reward</span>'), 1)
        # RED-07-2: faction/item names resolved in the reading path, never
        # bare IDs; the ID stays alongside the name as an explained pattern.
        self.assertIn('<a href="/factions/67">Synthetic Faction</a> (faction ID 67): 25', body)
        self.assertNotIn("faction 67: 25", body)
        self.assertIn("Source item", body)
        self.assertIn('href="/items/777">Synthetic Item</a>', body)
        self.assertIn('href="/items/778">Linked Only Item</a>', body)
        self.assertNotIn(">Item 777<", body)
        self.assertNotIn(">Item 778<", body)
        # RED-07-3: one typed Rewards block on v2 — no untyped Linked-items
        # union and no now-false "does not distinguish" caveat beside it.
        self.assertNotIn('<span class="fl">Linked items</span>', body)
        self.assertNotIn("the import does not distinguish them", body)
        self.assertNotIn(world_reason("rewards_not_in_export"), body)
        inside = body.split("<details", 1)[1]
        for field_name in ("rewards", "related_quest_items", "start_items",
                           "objectives_text_lines", "reputation_reward",
                           "source_item_id", "required_source_items"):
            self.assertIn(field_name, inside, field_name)
        self.assertIn("world:questie quest_rewards", inside)

    def test_v2_objective_lines_page_when_objective_text_null(self):
        status, _, body = self._get("/quests/9002")
        self.assertEqual(status, 200)
        self.assertIn("Lines without joined objective text.", body)

    def test_breadcrumb_label_and_duplicate_titles(self):  # YELLOW-07-2
        self.assertEqual(
            _server._QUEST_RELATION_LABELS.get("breadcrumb"), "Leads to")
        client = _schema.connect(self.db)
        world = _schema.connect(self.world)
        try:
            rec = _schema.quest(client, world, 9001)
            rec["fields"]["related_quests"] = [
                {"relation_type": "breadcrumb", "id": 9007,
                 "title": "World Only Quest"},
                {"relation_type": "breadcrumb", "id": 9010,
                 "title": "World Only Quest"},
                {"relation_type": "parent_quest", "id": 9009,
                 "title": "Synthetic Quest"},
            ]
            _, body = _server._quest_html(client, 9001, rec)
        finally:
            client.close()
            world.close()
        self.assertIn(
            'Leads to: <a href="/quests/9007">World Only Quest (ID 9007)</a>', body)
        self.assertIn(
            'Leads to: <a href="/quests/9010">World Only Quest (ID 9010)</a>', body)
        # A parent sharing this page's title is a different quest: show ID.
        self.assertIn(
            'Parent quest: <a href="/quests/9009">Synthetic Quest (ID 9009)</a>', body)
        self.assertNotIn("Related quest: World Only Quest", body)

    def test_manifest_layers_reflect_wiring(self):  # YELLOW-07-1
        status, data, _ = self._get("/api/v1/manifest")
        self.assertEqual(status, 200)
        self.assertEqual(data["layers"]["world"], "available")
        # YELLOW-10-1: records report api not_wired; manifest agrees.
        self.assertEqual(data["layers"]["api"], "not_wired")
        self.assertEqual(data["layers"]["client"], "available")

    def test_quest_text_decodes_line_breaks_escape_first(self):  # #225
        client = _schema.connect(self.db)
        world = _schema.connect(self.world)
        try:
            rec = _schema.quest(client, world, 9001)
            rec["fields"]["objective_text"] = "Line 1$bLine 2$BLine 3"
            rec["fields"]["objectives_text_lines"] = None
            rec["fields"]["description"] = (
                "<script>alert(1)</script>$b$bHello $n ($c/$r/$gman:lady;)\r\nDone."
            )
            rec["oracle"] = {"synthesised": True}
            rec["oracle_conflicts"] = [
                {
                    "field": "description",
                    "chosen_layer": "world:eglink",
                    "chosen_value": "Raw$b$bDrawer",
                    "other_layer": "world:questie",
                    "other_value": "Other$BValue",
                }
            ]
            _, body = _server._quest_html(client, 9001, rec)
        finally:
            client.close()
            world.close()

        # Rendered prose has <br> breaks, escaped HTML, and verbatim personalization tokens.
        self.assertIn("Line 1<br>Line 2<br>Line 3", body)
        self.assertIn(
            "&lt;script&gt;alert(1)&lt;/script&gt;<br><br>Hello $n ($c/$r/$gman:lady;)<br>Done.",
            body,
        )
        self.assertNotIn("<script>alert(1)</script>", body)
        # No literal $b/$B in the Details grid (outside the <details> drawer).
        details_section = body.split("<details><summary>Where this came from</summary>")[0]
        self.assertNotIn("$b", details_section)
        self.assertNotIn("$B", details_section)
        # Provenance drawer keeps raw stored strings intact.
        drawer_section = body.split("<details><summary>Where this came from</summary>")[1]
        self.assertIn("Raw$b$bDrawer", drawer_section)
        self.assertIn("Other$BValue", drawer_section)


if __name__ == "__main__":
    unittest.main()
