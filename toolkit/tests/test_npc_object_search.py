"""NPC/object detail + 5-kind search tests on synthetic fixtures.

Quest-slice part 2 (docs/evidence/QUEST-SLICE-BRIEF.md §4.2/§4.3/§8, fixtures D/E/F/G).
Synthetic client+world miniatures only: no QuestieDB rows, no real export.
"""

from __future__ import annotations

import json
import sqlite3
import sys
import tempfile
import threading
import unittest
import urllib.error
import urllib.parse
import urllib.request
from pathlib import Path

sys.path.insert(0, str(Path(__file__).resolve().parent))
sys.path.insert(0, str(Path(__file__).resolve().parents[1]))

try:
    import yaml
except ImportError:  # pragma: no cover - exercised by the test extra
    yaml = None

from test_notthott import make_db  # noqa: E402
from test_quest_slice import WORLD_SCHEMA, PROV  # noqa: E402
from test_openapi_contract import validate_schema  # noqa: E402
from notthott import fts  # noqa: E402
from notthott.search_merge import merge_search_rows  # noqa: E402
from notthott.server import make_server  # noqa: E402

COMMIT = PROV[1]
SHORT = COMMIT[:8]
TARGET_BUILD = PROV[2]
CLIENT_BUILD = "1.60.1.71542"

WORLD_ROW_MISSING = (
    f"Not in the QuestieDB world import at commit {SHORT}; "
    "corrections are not applied in this import."
)
SPAWNS_MISSING = "The QuestieDB entry records no spawn points."
CONFLICT_REASON = (
    "The world and client layers give different names; both are shown and "
    "neither is silently preferred."
)


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute(
            "CREATE TABLE QuestV2 (ID INTEGER, UniqueBitFlag INTEGER, UiQuestDetailsThemeID INTEGER)"
        )
        conn.executemany("INSERT INTO QuestV2 VALUES (?, 0, 0)", [(9001,), (9006,)])
        conn.execute("CREATE TABLE Creature (ID INTEGER, Name_lang TEXT)")
        conn.executemany(
            "INSERT INTO Creature VALUES (?, ?)",
            [
                (111, "Synthetic Giver"),
                (9101, "Client Twin"),
                (9102, "Client Only NPC"),
            ],
        )
        conn.execute("CREATE TABLE AreaTable (ID INTEGER, ZoneName TEXT, AreaName_lang TEXT)")
        conn.executemany(
            "INSERT INTO AreaTable VALUES (?, ?, ?)",
            [
                (10, "Testwood", "Testwood"),
                (12, "Test Vale", "Test Vale"),
                (40, "Test Peaks", "Test Peaks"),
                (44, "Test Redridge", "Test Redridge"),
            ],
        )
        conn.execute("CREATE TABLE QuestSort (ID INTEGER, SortName_lang TEXT)")
        conn.executemany("INSERT INTO QuestSort VALUES (?, ?)", [(5, "Test Sort")])
        conn.execute("CREATE TABLE GameObjects (ID INTEGER, Name_lang TEXT)")
        conn.executemany(
            "INSERT INTO GameObjects VALUES (?, ?)",
            [
                (6001, "Trailing "),  # trailing space is the point (A6 analogue)
                (6005, "Client Only Object"),
            ],
        )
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
            ("retrieved_at", PROV[3]),
        ):
            conn.execute("INSERT INTO import_meta VALUES (?,?,?,?,?,?)", (key, value, *PROV))
        quests = [
            # id, title, level, zone, objective, description, starts, ends, givers, finishers
            (9001, "Synthetic Quest", 20, 10, "Do it.", "Do it.",
             "[[111]]", "[[222]]", "[111]", "[222]"),
            (9002, "Beta Quest", 12, 33, "Finish it.", "Finish it.",
             None, None, "[]", "[111]"),
            (9006, "Object Start Quest", 10, 12, "Search.", "Search.",
             "[null, [555], [777]]", "[null, [556], null]", "[]", "[]"),
            (9007, "Both Ways Quest", 10, 12, "Both.", "Both.",
             "[null, [555]]", "[null, [555]]", "[]", "[]"),
            (9008, "Unclassified Quest", 10, 12, "Neither.", "Neither.",
             "[[111]]", "[[222]]", "[111]", "[222]"),
            (9300, "Needle", 5, 9, "Find it.", "Find it.",
             "[[111]]", "[[222]]", "[111]", "[222]"),
        ]
        # 20 low-ID substring matches for the cap-before-merge test (F6).
        quests += [
            (9200 + i, f"The Needle Threading {i}", 5, 9, "Find it.", "Find it.",
            "[[111]]", "[[222]]", "[]", "[]")
            for i in range(20)
        ]
        conn.executemany(
            "INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?,?, ?,?,?,?)",
            [(*q, *PROV) for q in quests],
        )
        conn.executemany(
            "INSERT INTO npcs VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (111, "Synthetic Giver", 10, '{"44": [[5.5, 6.5]], "10": [[1.5, 2.5], [3.5, 4.5]]}', "20-21", *PROV),
                (222, "Synthetic Finisher", 10, '{"10": [[3.5, 4.5]]}', "21", *PROV),
                (9101, "World Twin", 40, '{"40": [[1.0, 1.0]]}', "5", *PROV),
                (9104, "", 0, None, "50", *PROV),
                (9105, "No Spawn NPC", 0, None, "9", *PROV),
            ],
        )
        conn.executemany(
            "INSERT INTO objects VALUES (?,?,?,?,?, ?,?,?,?)",
            [
                (555, "Synthetic Object", 12, '{"12": [[9.5, 8.5]]}', "[9006, 9007, 9008]", *PROV),
                (556, "Other Object", 12, '{"12": [[9.5, 8.5]]}', "[9006]", *PROV),
                (6001, "Trailing", 44, '{"44": [[1.0, 2.0]]}', "[]", *PROV),
                (6002, "", 0, None, "[]", *PROV),
                (6003, "", 331, '{"331": [[7.0, 7.0]]}', "[]", *PROV),
                (6004, "No Spawn Object", 0, None, "[]", *PROV),
            ],
        )
        conn.executemany(
            "INSERT INTO items VALUES (?,?,?, ?,?,?,?)",
            [(777, "Synthetic Item", "[9006]", *PROV)],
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


class NpcObjectSearchBase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers = []
        self.httpd, self.port = self._start(world_db=self.world)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, world_db=None, db=None, fts_db=None):
        httpd = make_server(
            db or self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=world_db, fts_db=fts_db,
        )
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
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
            return exc.code, _maybe_json(body), body


class NpcDetailTests(NpcObjectSearchBase):
    def test_npc_full_record_and_reverse_lookups(self):  # D1/D2 analogue
        status, rec, _ = self._get("/api/v1/npcs/111")
        self.assertEqual(status, 200)
        self.assertEqual(rec["kind"], "npc")
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["missing"], [])
        f = rec["fields"]
        self.assertEqual(f["name"], "Synthetic Giver")
        self.assertEqual(f["client_name"], "Synthetic Giver")
        self.assertFalse(f["name_conflict"])
        self.assertEqual(f["level"], "20-21")
        self.assertEqual(f["zone_id"], 10)
        self.assertEqual(f["zone_kind"], "area")
        self.assertEqual(f["zone_name"], "Testwood")
        self.assertEqual(f["zone_name_source"], "client:AreaTable.AreaName_lang")
        self.assertEqual(f["spawns"], {"point_count": 3, "zones": [10, 44],
                                       "zone_names": {"10": "Testwood", "44": "Test Redridge"}})
        self.assertEqual(f["gives_quests"], [
            {"id": 9001, "title": "Synthetic Quest"},
            {"id": 9008, "title": "Unclassified Quest"},
            {"id": 9300, "title": "Needle"},
        ])
        self.assertEqual(f["finishes_quests"], [{"id": 9002, "title": "Beta Quest"}])
        self.assertEqual(
            rec["provenance"]["name"],
            {"layer": "world", "source": "world:questie npcs.name",
             "build": TARGET_BUILD, "locale": None, "exported_at": None,
             "status": "available"},
        )
        self.assertEqual(rec["provenance"]["client_name"]["layer"], "client")
        self.assertEqual(rec["provenance"]["client_name"]["build"], CLIENT_BUILD)
        self.assertIn("world:questie npcs.spawns", rec["provenance"]["spawns"]["source"])
        self.assertEqual(rec["world"]["target_build"], TARGET_BUILD)
        self.assertNotIn("zone_name_not_resolved", rec["gaps"])
        zn_prov = rec["provenance"]["zone_name"]
        self.assertEqual((zn_prov["layer"], zn_prov["build"], zn_prov["status"], zn_prov["source"]),
                         ("client", CLIENT_BUILD, "available", "client:AreaTable.AreaName_lang"))
        self.assertEqual(rec["provenance"]["zone_name_source"], zn_prov)

    def test_npc_world_only_client_name_missing(self):  # D1 analogue
        status, rec, _ = self._get("/api/v1/npcs/222")
        self.assertEqual(status, 200)
        self.assertEqual(rec["availability"], "available")
        self.assertIsNone(rec["fields"]["client_name"])
        prov = rec["provenance"]["client_name"]
        self.assertEqual(prov["status"], "not_available")
        self.assertEqual(prov["reason_code"], "client_row_missing")
        self.assertEqual(prov["reason"], "Not present in this client export's Creature table.")
        self.assertIn("client_row_missing", rec["gaps"])
        self.assertEqual(rec["fields"]["gives_quests"], [])
        self.assertEqual(rec["fields"]["finishes_quests"], [
            {"id": 9001, "title": "Synthetic Quest"},
            {"id": 9008, "title": "Unclassified Quest"},
            {"id": 9300, "title": "Needle"},
        ])

    def test_npc_no_spawns_zone_zero(self):  # D3 analogue
        status, rec, body = self._get("/api/v1/npcs/9105")
        self.assertEqual(status, 200)
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["missing"], ["spawns"])
        self.assertEqual(rec["fields"]["zone_id"], 0)
        self.assertEqual(rec["fields"]["zone_kind"], "unspecified")
        self.assertIsNone(rec["fields"]["zone_name"])
        self.assertIsNone(rec["fields"]["zone_name_source"])
        self.assertIn("zone_name_not_resolved", rec["gaps"])
        self.assertEqual(rec["provenance"]["zone_name"]["reason_code"], "zone_name_not_resolved")
        self.assertIsNone(rec["fields"]["spawns"])
        self.assertEqual(rec["provenance"]["spawns"]["reason_code"], "spawns_missing")
        self.assertEqual(rec["provenance"]["spawns"]["reason"], SPAWNS_MISSING)
        status, _, html = self._get("/npcs/9105")
        self.assertEqual(status, 200)
        self.assertIn("Zone not recorded (ID 0)", html)
        self.assertIn("not available", html)
        self.assertIn(SPAWNS_MISSING, html)

    def test_npc_empty_name_is_present(self):  # D4 analogue
        status, rec, _ = self._get("/api/v1/npcs/9104")
        self.assertEqual(status, 200)
        self.assertEqual(rec["fields"]["name"], "")
        self.assertEqual(rec["provenance"]["name"]["status"], "available")
        self.assertEqual(rec["missing"], ["spawns"])
        _, _, html = self._get("/npcs/9104")
        self.assertIn("empty — present, no text", html)

    def test_npc_name_conflict(self):  # D5/D6 analogue
        status, rec, _ = self._get("/api/v1/npcs/9101")
        self.assertEqual(status, 200)
        self.assertEqual(rec["fields"]["name"], "World Twin")
        self.assertEqual(rec["fields"]["client_name"], "Client Twin")
        self.assertTrue(rec["fields"]["name_conflict"])
        self.assertIn("name_conflict", rec["gaps"])
        self.assertEqual(rec["provenance"]["name"]["build"], TARGET_BUILD)
        self.assertEqual(rec["provenance"]["client_name"]["build"], CLIENT_BUILD)
        _, _, html = self._get("/npcs/9101")
        self.assertIn("World Twin", html)
        self.assertIn("Client Twin", html)
        self.assertIn(CONFLICT_REASON, html)

    def test_npc_client_only_partial(self):  # D7 analogue
        status, rec, _ = self._get("/api/v1/npcs/9102")
        self.assertEqual(status, 200)
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["layers"]["world"], "not_available")
        self.assertEqual(rec["fields"]["name"], "Client Only NPC")
        self.assertEqual(rec["provenance"]["name"]["layer"], "client")
        self.assertEqual(rec["provenance"]["name"]["build"], CLIENT_BUILD)
        self.assertEqual(rec["fields"]["client_name"], "Client Only NPC")
        self.assertFalse(rec["fields"]["name_conflict"])
        for field in ("level", "zone_id", "spawns"):
            self.assertIsNone(rec["fields"][field])
            self.assertEqual(rec["provenance"][field]["reason_code"], "world_row_missing")
            self.assertEqual(rec["provenance"][field]["reason"], WORLD_ROW_MISSING)
        self.assertIsNone(rec["fields"]["zone_name"])
        self.assertEqual(rec["provenance"]["zone_name"]["reason_code"], "world_row_missing")
        for field in ("level", "zone_id", "spawns"):
            self.assertIn(field, rec["missing"])
        _, _, html = self._get("/npcs/9102")
        self.assertIn("Client Only NPC", html)
        self.assertIn(WORLD_ROW_MISSING, html)

    def test_npc_not_found_and_invalid(self):  # D8/B4 analogue
        status, rec, _ = self._get("/api/v1/npcs/999999")
        self.assertEqual(status, 404)
        self.assertEqual(rec["availability"], "not_available")
        self.assertEqual(rec["missing"], ["record"])
        self.assertEqual(rec["gaps"], ["npc_not_found"])
        for bad in ("abc", "0", "-3", "99999999999999999999"):
            status, data, _ = self._get(f"/api/v1/npcs/{bad}")
            self.assertEqual(status, 400, bad)
            self.assertEqual(data, {"error": "invalid_id"})

    def test_npc_html_disclosure_and_pin(self):  # G1/G8 analogue
        status, _, html = self._get("/npcs/222")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Finisher</h1>", html)
        self.assertNotIn("<h1>NPC 222 —", html)
        self.assertIn(
            '<div class="crumb">NPCs<span class="sep" aria-hidden="true">›</span>Synthetic Finisher</div>',
            html,
        )
        # first line names level/kind and the resolved zone name (never a
        # raw zone ID alone, QA-05 RED-2); spawn rows still carry raw IDs
        self.assertIn('<p class="firstline">Synthetic Finisher is a level 21 NPC in Testwood (ID 10).</p>', html)
        firstline = html.split('<p class="firstline">', 1)[1].split("</p>", 1)[0]
        self.assertNotIn("zone 10", firstline)
        self.assertIn("Zone: Testwood (ID 10)", html)
        self.assertIn("name from the client AreaTable", html)
        self.assertIn("1 spawn points in Testwood (ID 10)", html)
        self.assertNotIn("in zone 10", html.split("<details>")[0])
        self.assertIn('<div class="grid record-grid">', html)
        self.assertNotIn('class="source-chip"', html.split("<details>", 1)[0])
        self.assertNotIn('href="/">Search</a>', html)
        self.assertIn('<a class="t" href="/api/v1/npcs/222">JSON</a>', html)
        self.assertLess(html.index("level 21 NPC"), html.index("<h2>Details</h2>"))
        self.assertIn("<details><summary>Where this came from</summary>", html)
        disclosure = html[html.index("<details>"):]
        for source in ("world:questie npcs.name", "world:questie npcs.level",
                       "world:questie npcs.zone", "world:questie npcs.spawns",
                       "client:Creature.Name_lang"):
            self.assertIn(source, disclosure)
        # G1a: ID visible in the Details grid, outside h1 and disclosure
        self.assertIn('<span class="fl">ID</span><span class="fv">222</span>', html)
        self.assertLess(html.index('<span class="fl">ID</span>'), html.index("<details>"))
        outside = html[:html.index("<details>")]
        self.assertNotIn(TARGET_BUILD, html.split("<h2>Details</h2>")[0])
        # pin note sits INSIDE the closed disclosure (RED-07-1), with the
        # G1 strings intact; YELLOW-07-3: spawns provenance carries the
        # world build instead of a blank.
        self.assertNotIn("record-provenance", html)
        pin_at = html.index('class="pin-note"')
        disclosure_end = html.index("</details>")
        self.assertGreater(pin_at, html.index("<details>"))
        self.assertLess(pin_at, disclosure_end)
        pin_segment = html[pin_at:disclosure_end]
        self.assertIn(TARGET_BUILD, pin_segment)
        self.assertIn(CLIENT_BUILD, pin_segment)
        self.assertIn("QuestieDB", pin_segment)
        self.assertIn("IDs are not adjusted", pin_segment)
        self.assertIn(f"npcs.spawns JSON (point_count and zones only; no coordinates exposed) · layer derived · build {TARGET_BUILD}", html)
        self.assertIn("Not present in this client export's Creature table.", html)
        self.assertNotIn("<img", html)
        self.assertNotIn("<canvas", html)
        # Spawn coordinates from the fixture must never render.
        self.assertNotIn("3.5, 4.5", html)


class ObjectDetailTests(NpcObjectSearchBase):
    def test_object_linked_quest_roles(self):  # E1/E2 analogue incl. both/neither
        status, rec, _ = self._get("/api/v1/objects/555")
        self.assertEqual(status, 200)
        self.assertEqual(rec["kind"], "object")
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["fields"]["name"], "Synthetic Object")
        self.assertEqual(rec["fields"]["zone_name"], "Test Vale")
        self.assertEqual(rec["fields"]["zone_name_source"], "client:AreaTable.AreaName_lang")
        self.assertEqual(rec["fields"]["spawns"],
                         {"point_count": 1, "zones": [12], "zone_names": {"12": "Test Vale"}})
        self.assertEqual(rec["provenance"]["spawns"]["build"], TARGET_BUILD)
        self.assertEqual(rec["fields"]["linked_quests"], [
            {"id": 9006, "title": "Object Start Quest", "role": "starts"},
            {"id": 9007, "title": "Both Ways Quest", "role": "starts_and_ends"},
            {"id": 9008, "title": "Unclassified Quest", "role": "unclassified"},
        ])
        _, _, html = self._get("/objects/555")
        for qid in (9006, 9007, 9008):
            self.assertIn(f'href="/quests/{qid}"', html)
        self.assertIn("starts and ends", html)
        self.assertNotIn("9.5, 8.5", html)

    def test_object_no_spawns_empty_linked(self):  # E3 analogue
        status, rec, html = self._get("/api/v1/objects/6004")
        self.assertEqual(status, 200)
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["missing"], ["spawns"])
        self.assertEqual(rec["fields"]["zone_id"], 0)
        self.assertEqual(rec["fields"]["zone_kind"], "unspecified")
        self.assertIsNone(rec["fields"]["zone_name"])
        self.assertEqual(rec["fields"]["linked_quests"], [])
        status, _, html = self._get("/objects/6004")
        self.assertIn("none recorded in the world layer", html)
        self.assertIn("Zone not recorded (ID 0)", html)
        self.assertIn(SPAWNS_MISSING, html)

    def test_object_empty_name_present_states(self):  # E4/E5 analogue
        status, rec, _ = self._get("/api/v1/objects/6002")
        self.assertEqual(status, 200)
        self.assertEqual(rec["fields"]["name"], "")
        self.assertEqual(rec["provenance"]["name"]["status"], "available")
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["missing"], ["spawns"])
        _, _, html = self._get("/objects/6002")
        self.assertIn("empty — present, no text", html)

        status, rec, _ = self._get("/api/v1/objects/6003")
        self.assertEqual(status, 200)
        self.assertEqual(rec["fields"]["name"], "")
        self.assertEqual(rec["fields"]["zone_id"], 331)
        self.assertIsNone(rec["fields"]["zone_name"])
        self.assertIn("zone_name_not_resolved", rec["gaps"])
        self.assertEqual(rec["availability"], "available")
        self.assertEqual(rec["missing"], [])

    def test_object_trailing_space_conflict(self):  # E6 analogue
        status, rec, _ = self._get("/api/v1/objects/6001")
        self.assertEqual(status, 200)
        self.assertEqual(rec["fields"]["name"], "Trailing")
        self.assertEqual(rec["fields"]["client_name"], "Trailing ")
        self.assertTrue(rec["fields"]["name_conflict"])
        self.assertIn("name_conflict", rec["gaps"])
        self.assertEqual(rec["fields"]["zone_id"], 44)
        self.assertEqual(rec["fields"]["zone_name"], "Test Redridge")
        self.assertNotIn("zone_name_not_resolved", rec["gaps"])
        _, _, html = self._get("/objects/6001")
        self.assertIn("Trailing ", html)
        self.assertIn(CONFLICT_REASON, html)

    def test_object_client_only_partial(self):  # E8 analogue
        status, rec, _ = self._get("/api/v1/objects/6005")
        self.assertEqual(status, 200)
        self.assertEqual(rec["availability"], "partial")
        self.assertEqual(rec["layers"]["world"], "not_available")
        self.assertEqual(rec["fields"]["name"], "Client Only Object")
        self.assertEqual(rec["provenance"]["name"]["layer"], "client")
        self.assertEqual(rec["provenance"]["name"]["build"], CLIENT_BUILD)
        self.assertEqual(rec["fields"]["client_name"], "Client Only Object")
        self.assertFalse(rec["fields"]["name_conflict"])
        for field in ("zone_id", "spawns"):
            self.assertIn(field, rec["missing"])
            self.assertEqual(rec["provenance"][field]["reason"], WORLD_ROW_MISSING)
        self.assertEqual(rec["fields"]["linked_quests"], [])

    def test_object_not_found_and_invalid(self):  # E9/B4 analogue
        status, rec, _ = self._get("/api/v1/objects/999999")
        self.assertEqual(status, 404)
        self.assertEqual(rec["gaps"], ["object_not_found"])
        self.assertEqual(rec["missing"], ["record"])
        for bad in ("abc", "0", "99999999999999999999"):
            status, data, _ = self._get(f"/api/v1/objects/{bad}")
            self.assertEqual((status, data), (400, {"error": "invalid_id"}))

    def test_object_html_disclosure(self):  # G1 analogue
        status, _, html = self._get("/objects/555")
        self.assertEqual(status, 200)
        self.assertIn("<h1>Synthetic Object</h1>", html)
        self.assertNotIn("<h1>Object 555 —", html)
        self.assertIn(
            '<div class="crumb">Objects<span class="sep" aria-hidden="true">›</span>Synthetic Object</div>',
            html,
        )
        self.assertIn(
            '<p class="firstline">Synthetic Object is an object in Test Vale (ID 12).</p>', html
        )
        firstline = html.split('<p class="firstline">', 1)[1].split("</p>", 1)[0]
        self.assertNotIn("zone 12", firstline)
        self.assertIn("Zone: Test Vale (ID 12)", html)
        self.assertIn('<div class="grid record-grid">', html)
        self.assertNotIn('class="source-chip"', html.split("<details>", 1)[0])
        self.assertNotIn('href="/">Search</a>', html)
        self.assertIn('<a class="t" href="/api/v1/objects/555">JSON</a>', html)
        disclosure = html[html.index("<details>"):]
        for source in ("world:questie objects.name", "world:questie objects.zone",
                       "world:questie objects.spawns",
                       "world:questie objects.quest_ids",
                       "client:GameObjects.Name_lang"):
            self.assertIn(source, disclosure)
        # G1a: ID visible in the Details grid, outside h1 and disclosure
        self.assertIn('<span class="fl">ID</span><span class="fv">555</span>', html)
        self.assertLess(html.index('<span class="fl">ID</span>'), html.index("<details>"))
        self.assertNotIn(TARGET_BUILD, html.split("<h2>Details</h2>")[0])
        self.assertNotIn("record-provenance", html)
        pin_at = html.index('class="pin-note"')
        disclosure_end = html.index("</details>")
        self.assertGreater(pin_at, html.index("<details>"))
        self.assertLess(pin_at, disclosure_end)
        footer = html[pin_at:disclosure_end]
        self.assertIn(TARGET_BUILD, footer)
        self.assertIn(CLIENT_BUILD, footer)
        self.assertIn("QuestieDB", footer)
        self.assertIn("IDs are not adjusted", footer)


class WorldUnavailableTests(NpcObjectSearchBase):
    def test_no_world_db_routes_503_search_unchanged(self):  # A2/F7 analogue
        _, port = self._start(world_db=None)
        for path in ("/api/v1/npcs/111", "/api/v1/objects/555", "/api/v1/quests/9001"):
            status, data, _ = self._get(path, port)
            self.assertEqual((status, data), (503, {"error": "world_unavailable"}), path)
        status, _, _ = self._get("/npcs/111", port)
        self.assertEqual(status, 503)
        # Search without --world-db is exactly the item/spell behaviour.
        status, data, _ = self._get("/api/v1/search?q=Sword", port)
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 2)
        self.assertEqual(
            [(r["kind"], r["id"]) for r in data["results"]],
            [("item", 18), ("item", 25)],
        )

    def test_missing_world_file_search_and_detail_503(self):  # A2 analogue
        missing = str(Path(self.tmp.name) / "nope.sqlite")
        _, port = self._start(world_db=missing)
        status, data, _ = self._get("/api/v1/search?q=Synthetic", port)
        self.assertEqual((status, data), (503, {"error": "world_unavailable"}))
        status, data, _ = self._get("/api/v1/npcs/111", port)
        self.assertEqual((status, data), (503, {"error": "world_unavailable"}))
        status, data, _ = self._get("/api/v1/objects/555", port)
        self.assertEqual((status, data), (503, {"error": "world_unavailable"}))


class SearchExtensionTests(NpcObjectSearchBase):
    def test_search_world_kinds_order_and_total(self):  # F1-F3/F7 analogue
        status, data, _ = self._get("/api/v1/search?q=Synthetic")
        self.assertEqual(status, 200)
        self.assertEqual(data["count"], 4)
        self.assertEqual(data["total"], 4)
        self.assertFalse(data["capped"])
        self.assertEqual(
            [(r["kind"], r["id"]) for r in data["results"]],
            [("quest", 9001), ("npc", 111), ("npc", 222), ("object", 555)],
        )
        for hit in data["results"]:
            self.assertIsNone(hit["quality_id"])
            self.assertIsNone(hit["icon_id"])

    def test_search_exact_id_across_kinds_empty_name(self):  # F4 analogue
        status, data, _ = self._get("/api/v1/search?q=9104")
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["results"][0]["kind"], "npc")
        self.assertEqual(data["results"][0]["name"], "")
        status, data, _ = self._get("/api/v1/search?q=6003")
        self.assertEqual(data["total"], 1)
        self.assertEqual(data["results"][0]["kind"], "object")
        self.assertEqual(data["results"][0]["name"], "")

    def test_search_cap_before_merge_surfaces_exact(self):  # F6 analogue
        status, data, _ = self._get("/api/v1/search?q=Needle&limit=5")
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 21)
        self.assertTrue(data["capped"])
        ids = [r["id"] for r in data["results"] if r["kind"] == "quest"]
        self.assertIn(9300, ids)
        self.assertEqual(data["results"][0]["id"], 9300)

    def test_search_html_links_and_copy(self):  # G10/G12 analogue
        status, _, html = self._get("/search?q=Synthetic")
        self.assertEqual(status, 200)
        for url in ('href="/quests/9001"', 'href="/npcs/111"', 'href="/objects/555"'):
            self.assertIn(url, html)
        for label in ("Quests", "NPCs", "Objects"):
            self.assertIn(label, html)
        self.assertNotIn("not searchable", html)
        for url in ("/quests/9001", "/npcs/111", "/objects/555"):
            status, _, _ = self._get(url)
            self.assertEqual(status, 200, url)
        status, _, home = self._get("/")
        self.assertEqual(status, 200)
        self.assertIn("quests, NPCs, vendors, trainers, and objects", home)
        self.assertNotIn("not searchable", home)

    def test_search_validation_unchanged(self):  # F8 analogue
        status, data, _ = self._get("/api/v1/search?q=")
        self.assertEqual((status, data.get("error")), (400, "query_required"))
        for bad in ("0", "21", "abc"):
            status, _, _ = self._get(f"/api/v1/search?q=x&limit={bad}")
            self.assertEqual(status, 400, bad)

    def test_search_with_fts_and_world_keeps_world_hits(self):  # F7 analogue
        index = str(Path(self.tmp.name) / "fts.sqlite")
        fts.build_index(self.db, index)
        _, port = self._start(world_db=self.world, fts_db=index)
        status, data, _ = self._get("/api/v1/search?q=Synthetic", port)
        self.assertEqual(status, 200)
        kinds_ids = [(r["kind"], r["id"]) for r in data["results"]]
        self.assertIn(("quest", 9001), kinds_ids)
        self.assertIn(("npc", 111), kinds_ids)
        self.assertIn(("object", 555), kinds_ids)
        self.assertEqual(data["total"], 4)
        status, _, html = self._get("/search?q=Synthetic", port)
        self.assertEqual(status, 200)
        self.assertIn('href="/npcs/111"', html)


class MergeRuleTests(unittest.TestCase):
    def test_fair_share_three_kinds(self):  # F6 analogue
        rows = merge_search_rows(
            [("Alpha item a", 10), ("Alpha item b", 11), ("Alpha item c", 12)],
            [],
            "alpha", 6,
            quest_candidates=[("Alpha quest a", 20), ("Alpha quest b", 21), ("Alpha quest c", 22)],
            npc_candidates=[("Alpha npc a", 30), ("Alpha npc b", 31), ("Alpha npc c", 32)],
        )
        # share = max(1, 6//3) = 2 per kind, all six fit, kind order then tier/id.
        self.assertEqual(
            rows,
            [("item", 10, "Alpha item a"), ("item", 11, "Alpha item b"),
             ("quest", 20, "Alpha quest a"), ("quest", 21, "Alpha quest b"),
             ("npc", 30, "Alpha npc a"), ("npc", 31, "Alpha npc b")],
        )

    def test_exact_id_first_across_kinds(self):  # F6 analogue
        rows = merge_search_rows(
            {}, None, "42", 10,
            candidates_by_kind={
                "item": [("The Answer", 42)],
                "quest": [("42nd Quest", 7)],
                "npc": [("Other", 42)],
                "object": [("42nd Object", 9)],
            },
        )
        # Exact-ID hits (item 42, npc 42) first in kind order, then the rest.
        self.assertEqual(
            [(k, i) for k, i, _ in rows],
            [("item", 42), ("npc", 42), ("quest", 7), ("object", 9)],
        )

    def test_two_kind_behaviour_matches_historical_half_split(self):  # F6 analogue
        items = [(f"Bolt item {i}", i) for i in range(10)]
        spells = [(f"Bolt spell {i}", 100 + i) for i in range(10)]
        rows = merge_search_rows(items, spells, "bolt", 4)
        self.assertEqual(
            [(k, i) for k, i, _ in rows],
            [("item", 0), ("item", 1), ("spell", 100), ("spell", 101)],
        )


class OpenApiWorldRecordTests(NpcObjectSearchBase):
    def test_npc_object_records_validate_against_schemas(self):  # H1 analogue
        if yaml is None:
            self.skipTest("PyYAML not available")
        spec = yaml.safe_load(
            Path(__file__).resolve().parents[1].joinpath("openapi.yaml").read_text()
        )
        components = spec["components"]["schemas"]
        self.assertIn("NpcRecord", components)
        self.assertIn("ObjectRecord", components)
        self.assertEqual(
            set(spec["paths"]),
            {
                "/api/v1/items/{itemId}", "/api/v1/spells/{spellId}",
                "/api/v1/quests/{questId}", "/api/v1/npcs/{npcId}",
                "/api/v1/objects/{objectId}", "/zones/{zoneId}", "/api/v1/dungeons/{mapId}", "/api/v1/item-sets/{itemSetId}", "/api/v1/reputation",
                "/api/v1/vendors", "/api/v1/vendors/{npcId}",
                "/api/v1/trainers", "/api/v1/trainers/{npcId}",
                "/api/v1/quests", "/api/v1/items",
                "/api/v1/factions/{factionId}", "/api/v1/factions/{factionId}/quests", "/api/v1/zones/{zoneId}",
                "/api/v1/search",
                "/api/v1/ask", "/api/v1/manifest", "/api/v1/coverage",
                "/api/v1/diff", "/api/v1/diff/{kind}",
                "/api/v1/data-releases", "/api/v1/data-releases/{releaseId}",
                "/api/v1/openapi.json", "/embed/tooltips.js", "/embed", "/model-files/{name}",
            },
        )
        try:
            import jsonschema  # noqa: F401
        except ImportError:
            self.skipTest("jsonschema not available")
        for path, schema_name in (
            ("/api/v1/npcs/111", "NpcRecord"),
            ("/api/v1/npcs/9102", "NpcRecord"),
            ("/api/v1/objects/555", "ObjectRecord"),
            ("/api/v1/objects/6005", "ObjectRecord"),
        ):
            status, rec, _ = self._get(path)
            self.assertEqual(status, 200, path)
            validate_schema(rec, schema_name, components)
        status, data, _ = self._get("/api/v1/search?q=Synthetic")
        self.assertEqual(status, 200)
        for hit in data["results"]:
            validate_schema(hit, "SearchHit", components)


if __name__ == "__main__":
    unittest.main()
