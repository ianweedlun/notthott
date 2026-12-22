"""Oracle-mode wiring tests on synthetic client+oracle fixtures.

No real Oracle/QuestieDB data: a hand-built miniature oracle sqlite
(schema copied from notthott.oracle._SCHEMA) served via --oracle, plus
the existing synthetic world fixture for the no-oracle fallback.
"""

from __future__ import annotations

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

from test_notthott import make_db  # noqa: E402
from test_quest_slice import make_world_db  # noqa: E402
from notthott.oracle import _SCHEMA as ORACLE_SCHEMA  # noqa: E402
from notthott.server import make_server  # noqa: E402

GENERATED_AT = "2026-12-22T21:13:46.943492+00:00"
BUILDS = {
    "client": "1.60.1.71542",
    "questie": "1.60.1.69893",
    "polestar": "1.60.1.71346",
    "eglink": "1.60.1.71542",
    "api": "1.60.1_70399",
}
Q = "world:questie"
P = "world:polestar"
E = "world:eglink"


def make_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.execute("CREATE TABLE QuestV2 (ID INTEGER PRIMARY KEY, UniqueBitFlag INTEGER, UiQuestDetailsThemeID INTEGER)")
        conn.executemany("INSERT INTO QuestV2 VALUES (?, 0, 0)", [(9001,), (9002,), (9003,)])
        conn.execute("CREATE TABLE AreaTable (ID INTEGER PRIMARY KEY, ZoneName TEXT, AreaName_lang TEXT)")
        conn.execute("INSERT INTO AreaTable VALUES (10, 'Test Zone', 'Test Zone')")
        conn.execute("CREATE TABLE QuestSort (ID INTEGER PRIMARY KEY, SortName_lang TEXT)")
        conn.execute("INSERT INTO QuestSort VALUES (5, 'Test Sort')")
        conn.execute("CREATE TABLE Creature (ID INTEGER PRIMARY KEY, Name_lang TEXT)")
        conn.executemany(
            "INSERT INTO Creature VALUES (?, ?)",
            [(301, "Client NPC Name"), (302, "Finisher NPC")],
        )
        conn.execute("CREATE TABLE GameObjects (ID INTEGER PRIMARY KEY, Name_lang TEXT)")
        conn.execute("INSERT INTO GameObjects VALUES (55, 'Client Object')")
        conn.commit()
    finally:
        conn.close()


def _quest_row(qid, **kw):
    cols = [
        "id", "title", "title_src", "level", "level_src", "zone", "zone_src",
        "zone_name", "zone_name_src", "side", "side_src", "min_level",
        "min_level_src", "races", "races_src", "classes", "classes_src",
        "type", "type_src", "description", "description_src",
        "objective_text", "objective_text_src", "givers", "givers_src",
        "finishers", "finishers_src", "prereq", "prereq_src",
        "typed_objectives", "typed_objectives_src", "item_rewards",
        "item_rewards_src", "reputation_rewards", "reputation_rewards_src",
        "money", "money_src", "present_in",
    ]
    row = {c: None for c in cols}
    row["id"] = qid
    row["present_in"] = json.dumps([Q, P, E])
    row.update(kw)
    return [row[c] for c in cols]


def make_oracle_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(ORACLE_SCHEMA)
        meta = {
            "rules_version": "1",
            "generated_at": GENERATED_AT,
            "layers_json": json.dumps({k: "present" for k in
                                       ("client", Q, P, E, "blizzard_api")}),
            "inputs_json": json.dumps(
                {short: {"build": b} for short, b in BUILDS.items()}),
        }
        conn.executemany("INSERT INTO oracle_meta VALUES (?, ?)", meta.items())

        quests = [
            _quest_row(
                9001,
                title="Oracle Title", title_src=Q,
                level=10, level_src=Q, zone=10, zone_src=Q,
                zone_name="Test Zone", zone_name_src="client",
                side=1, side_src=P, min_level=5, min_level_src=P,
                races="18446744073709551615", races_src=P,
                classes=255, classes_src=P, type=1, type_src=P,
                description="Completion text.", description_src=E,
                objective_text="Do the oracle thing", objective_text_src=E,
                givers=json.dumps([{"id": 301, "kind": "npc"}]), givers_src=Q,
                finishers=json.dumps(
                    [{"id": 302, "kind": "npc"}, {"id": 55, "kind": "object"}]),
                finishers_src=Q,
                prereq=json.dumps(
                    [{"quest": 8999, "mode": "any", "breadcrumb": False}]),
                prereq_src=P,
                typed_objectives=json.dumps(
                    [{"n": 1, "kind": "item", "target": 182, "count": 1}]),
                typed_objectives_src=P,
                item_rewards=json.dumps([
                    {"id": 25, "kind": "item", "count": 1},
                    {"id": 17, "kind": "choice", "count": None},
                ]),
                item_rewards_src=P,
                reputation_rewards=json.dumps([{"faction": 67, "amount": 25}]),
                reputation_rewards_src=Q,
                money=1234, money_src=E,
            ),
            # Zero conflicts; honest nulls + present-empty vs missing.
            _quest_row(
                9002,
                title="Quiet Quest", title_src=Q,
                level=20, level_src=Q, zone=10, zone_src=Q,
                zone_name="Test Zone", zone_name_src="client",
                description="", description_src=E,
                objective_text=None, objective_text_src=None,
                givers="[]", givers_src=Q,
                finishers=json.dumps([{"id": 302, "kind": "npc"}]),
                finishers_src=Q,
                item_rewards="[]", item_rewards_src=Q,
                present_in=json.dumps([Q]),
            ),
            # Rewards explicitly missing (NULL), unlike 9002's present-empty.
            _quest_row(
                9003,
                title="Rewardless Quest", title_src=Q,
                level=30, level_src=Q, zone=10, zone_src=Q,
                zone_name="Test Zone", zone_name_src="client",
                objective_text="Collect things", objective_text_src=Q,
                givers=json.dumps([{"id": 301, "kind": "npc"}]), givers_src=Q,
                finishers=json.dumps([{"id": 302, "kind": "npc"}]),
                finishers_src=Q,
                item_rewards=None, item_rewards_src=None,
                present_in=json.dumps([Q]),
            ),
        ]
        conn.executemany(
            f"INSERT INTO quests VALUES ({','.join('?' * len(quests[0]))})", quests)

        conn.executemany(
            "INSERT INTO npcs VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [
                (301, "Oracle NPC", Q, 10, 12, Q, 10, Q, "the Tester", P,
                 json.dumps([{"map": 1, "x": 1.0, "y": 2.0, "z": None},
                             {"map": 1, "x": 1.5, "y": 2.5, "z": None}]),
                 2, Q, json.dumps([Q, P])),
                (302, "Finisher NPC", Q, 21, 21, Q, None, None, None, None,
                 None, 0, None, json.dumps([Q])),
            ],
        )
        conn.executemany(
            "INSERT INTO objects VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [
                (55, "Oracle Object", P, 2, P, None, None, "[9001, 9999]", Q,
                 "[]", 0, Q, json.dumps([P, Q])),
            ],
        )
        conn.executemany(
            "INSERT INTO items VALUES (?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?,?)",
            [
                (25, "Worn Shortsword", "client", 0, "client", 1, "client",
                 1, "client", 0, "client", 5, "client", 9, "client", 100,
                 "client", json.dumps(["client"])),
                (17, "Choice Charm", Q, None, None, None, None, None, None,
                 None, None, None, None, None, None, None, None,
                 json.dumps([Q])),
            ],
        )
        conn.executemany(
            "INSERT INTO oracle_conflicts VALUES (?,?,?,?,?,?,?,?,?,?)",
            [
                ("quest", 9001, "title", Q, "Oracle Title", BUILDS["questie"],
                 P, "Polestar Title", BUILDS["polestar"], "1"),
                ("quest", 9001, "reputation_rewards", Q, "[[67,25]]",
                 BUILDS["questie"], P, "[[67,250]]", BUILDS["polestar"], "1"),
                ("npc", 301, "level", Q, "[10,12]", BUILDS["questie"],
                 P, "[9,11]", BUILDS["polestar"], "1"),
            ],
        )
        conn.commit()
    finally:
        conn.close()


class OracleServeMixin:
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        root = Path(self.tmp.name)
        self.db = str(root / "export.sqlite")
        make_client_db(self.db)
        self.oracle = str(root / "oracle.sqlite")
        make_oracle_db(self.oracle)
        self.world = str(root / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(root / "corrections.jsonl")
        self.log = str(root / "access.jsonl")
        self._servers: list = []

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, **kw):
        httpd = make_server(self.db, self.audit, "127.0.0.1", 0,
                            log_path=self.log, **kw)
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd.server_address[1]

    def _get(self, path, port):
        try:
            with urllib.request.urlopen(
                    f"http://127.0.0.1:{port}{path}", timeout=5) as resp:
                body = resp.read().decode()
                return resp.status, body
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _get_json(self, path, port):
        status, body = self._get(path, port)
        return status, json.loads(body) if body else None, body


class OracleQuestApiTest(OracleServeMixin, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.port = self._start(oracle_db=self.oracle)

    def test_oracle_quest_fields_and_provenance(self):
        status, data, _ = self._get_json("/api/v1/quests/9001", self.port)
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(f["title"], "Oracle Title")
        self.assertEqual(prov["title"]["layer"], Q)
        self.assertEqual(prov["title"]["build"], BUILDS["questie"])
        self.assertEqual(prov["title"]["source"], "oracle:quests.title")
        self.assertEqual(f["rewards"], [
            {"id": 25, "name": "Worn Shortsword", "kind": "item", "count": 1},
            {"id": 17, "name": "Choice Charm", "kind": "choice", "count": None},
        ])
        self.assertEqual(prov["rewards"]["layer"], P)
        self.assertEqual(f["reputation_rewards"], [{"faction": 67, "amount": 25}])
        self.assertEqual(f["money"], 1234)
        self.assertEqual(prov["money"]["layer"], E)
        self.assertEqual(f["typed_objectives"],
                         [{"n": 1, "kind": "item", "target": 182, "count": 1}])
        self.assertEqual(f["prereq"],
                         [{"quest": 8999, "mode": "any", "breadcrumb": False}])
        self.assertEqual((f["side"], f["min_level"], f["classes"], f["type"]),
                         (1, 5, 255, 1))
        self.assertEqual(f["races"], 18446744073709551615)
        self.assertEqual(f["givers"],
                         {"npcs": [{"id": 301, "name": "Oracle NPC"}],
                          "objects": [], "items": []})
        self.assertEqual(f["finishers"]["objects"],
                         [{"id": 55, "name": "Oracle Object"}])
        self.assertNotIn("related_quests", f)
        self.assertNotIn("linked_items", f)

    def test_oracle_quest_xp_honest_note_and_block(self):
        _, data, _ = self._get_json("/api/v1/quests/9001", self.port)
        self.assertIsNone(data["fields"]["xp"])
        xp_prov = data["provenance"]["xp"]
        self.assertEqual(xp_prov["status"], "not_available")
        self.assertEqual(xp_prov["reason_code"], "xp_not_in_oracle")
        self.assertIn("not synthesised", xp_prov["reason"])
        self.assertNotIn("xp_not_in_oracle", data["gaps"])
        self.assertEqual(data["oracle"]["rules_version"], "1")
        self.assertEqual(data["oracle"]["generated_at"], GENERATED_AT)
        self.assertEqual(data["oracle"]["present_in"], [Q, P, E])
        self.assertEqual(data["layers"]["oracle"], "available")

    def test_oracle_quest_conflicts_ledger(self):
        _, data, _ = self._get_json("/api/v1/quests/9001", self.port)
        conflicts = data["oracle_conflicts"]
        self.assertEqual(len(conflicts), 2)
        by_field = {c["field"]: c for c in conflicts}
        self.assertEqual(by_field["title"]["other_layer"], P)
        self.assertEqual(by_field["title"]["other_value"], "Polestar Title")
        self.assertEqual(by_field["title"]["chosen_layer"], Q)
        # JSON ledger values are decoded for the API consumer.
        self.assertEqual(by_field["reputation_rewards"]["other_value"], [[67, 250]])
        self.assertEqual(by_field["reputation_rewards"]["chosen_value"], [[67, 25]])

    def test_empty_vs_missing_and_honest_nulls(self):
        _, quiet, _ = self._get_json("/api/v1/quests/9002", self.port)
        # 648-honest null: objective text stays null with an honest reason.
        self.assertIsNone(quiet["fields"]["objective_text"])
        self.assertEqual(
            quiet["provenance"]["objective_text"]["reason_code"],
            "objective_text_missing")
        self.assertIn("objective_text_missing", quiet["gaps"])
        # Empty string is a present value, distinct from missing.
        self.assertEqual(quiet["fields"]["description"], "")
        self.assertEqual(quiet["provenance"]["description"]["status"], "available")
        # Present-empty rewards [] (available) vs missing NULL on 9003.
        self.assertEqual(quiet["fields"]["rewards"], [])
        self.assertEqual(quiet["provenance"]["rewards"]["status"], "available")

        _, missing, _ = self._get_json("/api/v1/quests/9003", self.port)
        self.assertIsNone(missing["fields"]["rewards"])
        self.assertEqual(missing["provenance"]["rewards"]["status"], "not_available")
        self.assertEqual(missing["provenance"]["rewards"]["reason_code"],
                         "rewards_not_recorded")
        self.assertIn("rewards_not_recorded", missing["gaps"])

    def test_zero_conflicts_record(self):
        _, data, _ = self._get_json("/api/v1/quests/9002", self.port)
        self.assertEqual(data["oracle_conflicts"], [])

    def test_oracle_quest_not_found(self):
        status, data, _ = self._get_json("/api/v1/quests/424242", self.port)
        self.assertEqual(status, 404)
        self.assertEqual(data["gaps"], ["quest_not_found"])
        self.assertEqual(data["oracle"]["present_in"], [])
        self.assertEqual(data["oracle_conflicts"], [])


class OraclePageTest(OracleServeMixin, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.port = self._start(oracle_db=self.oracle)

    def test_quest_page_drawer_ledger_and_attribution(self):
        status, body = self._get("/quests/9001", self.port)
        self.assertEqual(status, 200)
        self.assertIn("Oracle Title", body)
        self.assertIn("also in world:polestar: Polestar Title", body)
        self.assertIn("also in world:polestar: [[67,250]]", body)
        self.assertIn("chosen: world:questie: Oracle Title", body)
        self.assertIn("GPL-3.0-only", body)
        self.assertIn(
            "Data from Efficient Games (https://efficient.games), "
            "licensed under CC BY 4.0.", body)
        self.assertIn("QuestieDB Forever (layer world:questie)", body)
        self.assertIn("(choice)", body)
        self.assertIn("XP is not synthesised", body)
        self.assertIn("layer world:questie", body)

    def test_quest_page_zero_conflicts_says_none(self):
        status, body = self._get("/quests/9002", self.port)
        self.assertEqual(status, 200)
        self.assertIn(
            "No conflicts recorded for this record in the Oracle ledger.", body)

    def test_npc_page_drawer_ledger(self):
        status, body = self._get("/npcs/301", self.port)
        self.assertEqual(status, 200)
        self.assertIn("also in world:polestar: [9,11]", body)
        self.assertIn("Oracle NPC", body)


class OracleNpcObjectTest(OracleServeMixin, unittest.TestCase):
    def setUp(self):
        super().setUp()
        self.port = self._start(oracle_db=self.oracle)

    def test_oracle_npc(self):
        status, data, _ = self._get_json("/api/v1/npcs/301", self.port)
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(f["name"], "Oracle NPC")
        self.assertEqual(prov["name"]["layer"], Q)
        self.assertEqual(f["level"], "10-12")
        self.assertEqual((f["level_min"], f["level_max"]), (10, 12))
        self.assertEqual(prov["level"]["layer"], Q)
        self.assertEqual(f["subname"], "the Tester")
        self.assertEqual(prov["subname"]["layer"], P)
        self.assertEqual(f["spawns"], {"point_count": 2, "zones": [1]})
        self.assertEqual(f["gives_quests"], [
            {"id": 9001, "title": "Oracle Title"},
            {"id": 9003, "title": "Rewardless Quest"},
        ])
        self.assertEqual(f["client_name"], "Client NPC Name")
        self.assertTrue(f["name_conflict"])
        self.assertEqual(len(data["oracle_conflicts"]), 1)
        self.assertEqual(data["oracle_conflicts"][0]["field"], "level")

    def test_oracle_object(self):
        status, data, _ = self._get_json("/api/v1/objects/55", self.port)
        self.assertEqual(status, 200)
        f, prov = data["fields"], data["provenance"]
        self.assertEqual(f["name"], "Oracle Object")
        self.assertEqual(f["type"], 2)
        self.assertEqual(prov["type"]["layer"], P)
        self.assertEqual(f["linked_quests"], [
            {"id": 9001, "title": "Oracle Title", "role": "ends"},
            {"id": 9999, "title": None, "role": "unclassified"},
        ])
        # Present-empty spawns list is a value, not missing.
        self.assertEqual(f["spawns"], {"point_count": 0, "zones": []})
        self.assertEqual(prov["spawns"]["status"], "available")


class OracleFallbackTest(OracleServeMixin, unittest.TestCase):
    def test_no_oracle_fallback_identical(self):
        port = self._start(world_db=self.world)
        status, data, body = self._get_json("/api/v1/quests/9001", port)
        self.assertEqual(status, 200)
        self.assertNotIn("oracle", data)
        self.assertNotIn("oracle_conflicts", data)
        self.assertEqual(data["fields"]["title"], "Synthetic Quest")
        self.assertIsNone(data["fields"]["rewards"])  # v1 fixture
        self.assertIn("rewards_not_in_export", data["gaps"])
        self.assertEqual(data["provenance"]["title"]["layer"], "world")

        status, page = self._get("/quests/9001", port)
        self.assertEqual(status, 200)
        self.assertNotIn("also in world:polestar", page)
        self.assertNotIn("GPL-3.0-only", page)
        self.assertNotIn("No conflicts recorded", page)

    def test_oracle_wins_over_world_when_both_set(self):
        port = self._start(world_db=self.world, oracle_db=self.oracle)
        _, data, _ = self._get_json("/api/v1/quests/9001", port)
        self.assertEqual(data["fields"]["title"], "Oracle Title")
        self.assertIn("oracle", data)

    def test_unreadable_oracle_is_503_oracle_unavailable(self):
        port = self._start(oracle_db="/nonexistent/oracle.sqlite")
        status, data, _ = self._get_json("/api/v1/quests/9001", port)
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "oracle_unavailable")

        status, page = self._get("/quests/9001", port)
        self.assertEqual(status, 503)
        self.assertIn("oracle_unavailable", page)

        status, data, _ = self._get_json("/api/v1/npcs/301", port)
        self.assertEqual(status, 503)
        self.assertEqual(data["error"], "oracle_unavailable")


if __name__ == "__main__":
    unittest.main()
