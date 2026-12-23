"""Reputation R1 hub/API tests (synthetic fixtures only, synthetic labels).

Pins the ruled semantics of REPUTATION-PAGES-BRIEF §4.2/§5/§11.1:
factions default view, internal/template markers, honest zero states,
world-only quest marker, conflict boolean/counts only (the losing
layer's stored value must never leak), 50/100 paging, and 400s for
invalid parameters.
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
from notthott.server import make_server  # noqa: E402

SECRET_OTHER_VALUE = "synthetic-other-layer-value"


def make_reputation_client_db(path: str) -> None:
    make_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE Faction (ID INTEGER, Name_lang TEXT, Description_lang TEXT,
                                  ReputationIndex INTEGER, ParentFactionID INTEGER);
            CREATE TABLE FactionTemplate (ID INTEGER, Faction INTEGER, FactionGroup INTEGER);
            CREATE TABLE QuestV2 (ID INTEGER, UniqueBitFlag INTEGER, UiQuestDetailsThemeID INTEGER);
            CREATE TABLE AreaTable (ID INTEGER, AreaName_lang TEXT, ZoneName TEXT);
            """
        )
        conn.execute("ALTER TABLE ItemSparse ADD COLUMN MinFactionID INTEGER")
        conn.executemany(
            "INSERT INTO Faction VALUES (?,?,?,?,?)",
            [
                (1, "Synthetic Internal One", "", -1, 0),
                (14, "Synthetic Internal Fourteen", "", -1, 0),
                (69, "Synthetic Alpha", "Synthetic description.", 21, 470),
                (470, "Synthetic Parent", None, 0, 0),
                (2794, "Synthetic Internal Big", "", -1, 0),
                (9001, "Synthetic Zero", "", -5, 0),
                (9002, None, None, 3, 69),
            ],
        )
        conn.executemany(
            "INSERT INTO FactionTemplate VALUES (?,?,?)",
            [(1, 69, 1), (2, 69, 7), (3, 470, 2)],
        )
        conn.executemany(
            "INSERT INTO QuestV2 VALUES (?,?,?)",
            [(101, 0, 0), (103, 0, 0), (105, 0, 0)],
        )
        conn.executemany(
            "INSERT INTO AreaTable VALUES (?,?,?)",
            [(10, "Syntheticwood", "Syntheticwood")],
        )
        conn.execute("UPDATE ItemSparse SET MinFactionID = 69 WHERE ID IN (25, 18)")
        conn.commit()
    finally:
        conn.close()


def make_reputation_oracle_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE oracle_meta (key TEXT, value TEXT);
            CREATE TABLE quests (id INTEGER, title TEXT, level INTEGER, zone INTEGER,
                                 zone_name TEXT, givers TEXT, finishers TEXT,
                                 reputation_rewards TEXT, reputation_rewards_src TEXT);
            CREATE TABLE oracle_conflicts (kind TEXT, entity_id INTEGER, field TEXT,
                                           chosen_layer TEXT, chosen_value TEXT,
                                           chosen_build TEXT, other_layer TEXT,
                                           other_value TEXT, other_build TEXT,
                                           rules_version TEXT);
            """
        )
        inputs = json.dumps({
            "questie": {"build": "1.60.1.69893"},
            "polestar": {"build": "1.60.1.71346"},
        })
        conn.executemany(
            "INSERT INTO oracle_meta VALUES (?,?)",
            [("rules_version", "1"), ("generated_at", "2026-12-22T00:00:00+00:00"),
             ("inputs_json", inputs)],
        )
        quests = [
            (101, "Synthetic One", 10, 10, "Syntheticwood",
             '[{"id": 288, "kind": "npc"}]', '[{"id": 288, "kind": "npc"}]',
             '[{"faction": 69, "amount": 25}, {"faction": 470, "amount": -5}]',
             "world:questie"),
            (102, "Synthetic Two", None, 99, None,
             "[]", '[{"id": 55, "kind": "item"}]',
             '[{"faction": 69, "amount": 6.25}]', "world:questie"),
            (103, None, 3, None, None, "[]", "[]",
             "[[470, 100]]", "world:questie"),
            (104, "Synthetic Empty", 1, 10, "Syntheticwood", "[]", "[]",
             "[]", "world:questie"),
            (105, "Synthetic Dup", 7, 10, None, "[]", "[]",
             '[{"faction": 69, "amount": 10}, {"faction": 69, "amount": 99}]',
             "world:questie"),
        ]
        conn.executemany("INSERT INTO quests VALUES (?,?,?,?,?,?,?,?,?)", quests)
        conn.execute(
            "INSERT INTO oracle_conflicts VALUES ('quest',102,'reputation_rewards',"
            "'world:questie','[]','1.60.1.69893','world:polestar',?,"
            "'1.60.1.71346','1')",
            (SECRET_OTHER_VALUE,),
        )
        conn.commit()
    finally:
        conn.close()


class ReputationBase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_reputation_client_db(self.db)
        self.oracle = str(Path(self.tmp.name) / "oracle.sqlite")
        make_reputation_oracle_db(self.oracle)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers = []
        self.httpd, self.port = self._start(oracle_db=self.oracle)
        self.nhttpd, self.nport = self._start(oracle_db=None)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, oracle_db):
        httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, oracle_db=oracle_db,
        )
        threading.Thread(target=httpd.serve_forever, daemon=True).start()
        self._servers.append(httpd)
        return httpd, httpd.server_address[1]

    def _get(self, path: str, port: int | None = None) -> tuple[int, str]:
        url = f"http://127.0.0.1:{port or self.port}{path}"
        try:
            with urllib.request.urlopen(url, timeout=5) as resp:
                return resp.status, resp.read().decode()
        except urllib.error.HTTPError as exc:
            return exc.code, exc.read().decode()

    def _get_json(self, path: str, port: int | None = None) -> tuple[int, dict, str]:
        status, body = self._get(path, port)
        return status, json.loads(body) if body else {}, body


class TestReputationApi(ReputationBase):
    def test_factions_default_envelope_and_counts(self):
        status, data, _ = self._get_json("/api/v1/reputation")
        self.assertEqual(status, 200)
        self.assertEqual(data["view"], "factions")
        self.assertEqual(data["total"], 7)
        self.assertEqual(data["page"], 1)
        self.assertEqual(data["page_size"], 50)
        self.assertEqual(data["pages"], 1)
        self.assertEqual(data["counts"]["factions"], 7)
        self.assertEqual(data["counts"]["factions_with_rep_quests"], 2)
        self.assertEqual(data["counts"]["factions_zero_rep_quests"], 5)
        self.assertEqual(data["counts"]["rep_quests"], 4)
        self.assertEqual(data["counts"]["rep_pairs"], 5)
        self.assertEqual(data["counts"]["conflict_quests"], 1)
        self.assertEqual(data["counts"]["in_client_rep_quests"], 3)
        self.assertEqual(data["counts"]["world_only_rep_quests"], 1)
        self.assertEqual(data["counts"]["internal_template_factions"], 3)
        by_id = {r["id"]: r for r in data["rows"]}
        alpha = by_id[69]
        self.assertEqual(alpha["rep_quest_count"], 3)
        self.assertEqual(alpha["rep_pair_count"], 3)
        self.assertEqual(alpha["conflict_quest_count"], 1)
        self.assertEqual(alpha["template_rows"], 2)
        self.assertEqual(alpha["item_link_rows"], 2)
        self.assertEqual(alpha["parent_id"], 470)
        self.assertEqual(alpha["parent_name"], "Synthetic Parent")
        self.assertEqual(alpha["description_state"], "present")
        self.assertEqual(by_id[1]["description"], "")
        self.assertEqual(by_id[1]["description_state"], "empty")
        self.assertTrue(by_id[1]["internal_template"])
        self.assertTrue(by_id[2794]["internal_template"])
        self.assertFalse(alpha["internal_template"])
        self.assertIsNone(by_id[470]["description"])
        self.assertEqual(by_id[470]["description_state"], "missing")
        self.assertEqual(by_id[470]["reputation_index"], 0)
        self.assertIsNone(by_id[9002]["name"])
        self.assertEqual(by_id[9001]["rep_quest_count"], 0)

    def test_factions_filters_sort_and_paging(self):
        status, data, _ = self._get_json("/api/v1/reputation?parent=470")
        self.assertEqual((status, data["total"]), (200, 1))
        self.assertNotIn("counts", data)
        status, data, _ = self._get_json("/api/v1/reputation?min_rep_quests=3")
        self.assertEqual([r["id"] for r in data["rows"]], [69])
        status, data, _ = self._get_json("/api/v1/reputation?q=alpha")
        self.assertEqual([r["id"] for r in data["rows"]], [69])
        status, data, _ = self._get_json("/api/v1/reputation?sort=rep_quests")
        self.assertEqual(data["rows"][0]["id"], 69)
        status, data, _ = self._get_json("/api/v1/reputation?page=2&page_size=3")
        self.assertEqual((data["total"], data["pages"], len(data["rows"])), (7, 3, 3))
        status, data, _ = self._get_json("/api/v1/reputation?page=99&page_size=3")
        self.assertEqual((status, data["total"], data["rows"]), (200, 7, []))

    def test_quests_view_parity_shape_and_no_other_layer(self):
        status, data, raw = self._get_json("/api/v1/reputation?view=quests&page_size=100")
        self.assertEqual(status, 200)
        self.assertEqual(data["total"], 4)
        self.assertNotIn(SECRET_OTHER_VALUE, raw)
        self.assertNotIn("other_value", raw)
        by_id = {r["id"]: r for r in data["rows"]}
        self.assertEqual(by_id[101]["reputation_rewards"], [
            {"faction_id": 69, "faction_name": "Synthetic Alpha", "amount": 25},
            {"faction_id": 470, "faction_name": "Synthetic Parent", "amount": -5},
        ])
        self.assertTrue(by_id[101]["in_client"])
        self.assertFalse(by_id[102]["in_client"])
        self.assertTrue(by_id[102]["conflict"])
        self.assertEqual(by_id[102]["rules_version"], "1")
        self.assertEqual(by_id[102]["reputation_rewards"][0]["amount"], 6.25)
        self.assertIsNone(by_id[102]["zone_name"])
        self.assertEqual(by_id[102]["zone_id"], 99)
        self.assertEqual(by_id[105]["reputation_rewards"],
                         [{"faction_id": 69, "faction_name": "Synthetic Alpha", "amount": 10}])
        self.assertEqual(by_id[103]["reputation_rewards"],
                         [{"faction_id": 470, "faction_name": "Synthetic Parent", "amount": 100}])
        self.assertEqual(by_id[103]["givers"], [])

    def test_quests_filters(self):
        status, data, _ = self._get_json("/api/v1/reputation?view=quests&faction=69")
        self.assertEqual((status, data["total"]), (200, 3))
        status, data, _ = self._get_json("/api/v1/reputation?view=quests&in_client=0")
        self.assertEqual([r["id"] for r in data["rows"]], [102])
        status, data, _ = self._get_json("/api/v1/reputation?view=quests&conflict=1")
        self.assertEqual([r["id"] for r in data["rows"]], [102])
        status, data, _ = self._get_json("/api/v1/reputation?view=quests&q=102")
        self.assertEqual([r["id"] for r in data["rows"]], [102])
        status, data, _ = self._get_json("/api/v1/reputation?view=quests&sort=level")
        self.assertEqual(data["rows"][0]["id"], 103)

    def test_invalid_params_are_specific_400s(self):
        cases = [
            ("/api/v1/reputation?view=bogus", "invalid_view"),
            ("/api/v1/reputation?page=0", "invalid_page"),
            ("/api/v1/reputation?page_size=101", "invalid_page_size"),
            ("/api/v1/reputation?page_size=0", "invalid_page_size"),
            ("/api/v1/reputation?sort=bogus", "invalid_sort"),
            ("/api/v1/reputation?view=quests&sort=name", "invalid_sort"),
            ("/api/v1/reputation?view=quests&faction=9001", "invalid_faction"),
            ("/api/v1/reputation?view=quests&faction=999999", "invalid_faction"),
            ("/api/v1/reputation?view=quests&faction=abc", "invalid_faction"),
            ("/api/v1/reputation?view=quests&in_client=2", "invalid_in_client"),
            ("/api/v1/reputation?view=quests&conflict=yes", "invalid_conflict"),
            ("/api/v1/reputation?parent=999999", "invalid_parent"),
            ("/api/v1/reputation?min_rep_quests=-1", "invalid_min_rep_quests"),
        ]
        for path, code in cases:
            with self.subTest(path=path):
                status, data, _ = self._get_json(path)
                self.assertEqual(status, 400, path)
                self.assertEqual(data["error"], code, path)
                self.assertTrue(data.get("detail"), path)

    def test_api_503_without_oracle(self):
        status, data, _ = self._get_json("/api/v1/reputation", port=self.nport)
        self.assertEqual(status, 503)
        self.assertIn("unavailable", data["error"])


class TestReputationHtml(ReputationBase):
    def test_factions_page(self):
        status, body = self._get("/reputation")
        self.assertEqual(status, 200)
        self.assertIn('href="/reputation">Reputation</a>', body)
        self.assertIn("7 factions in the client export", body)
        self.assertIn("internal/template", body)
        self.assertIn("Synthetic Alpha", body)
        self.assertIn("none recorded", body)
        self.assertIn("view=quests", body)
        self.assertIn("faction=69", body)
        self.assertIn("Where this came from", body)
        self.assertNotIn(SECRET_OTHER_VALUE, body)

    def test_quests_page_states(self):
        status, body = self._get("/reputation?view=quests&faction=69")
        self.assertEqual(status, 200)
        self.assertIn("Synthetic Two", body)
        self.assertIn("ledger conflict", body)
        self.assertIn("Not in this client export", body)
        self.assertIn("Zone 99", body)
        self.assertIn("6.25", body)
        self.assertIn('href="/items/55"', body)
        self.assertNotIn(SECRET_OTHER_VALUE, body)

        status, body = self._get("/reputation?view=quests")
        self.assertEqual(status, 200)
        self.assertIn("Quest 103 (name not resolved)", body)
        self.assertIn("no giver/finisher recorded", body)

    def test_html_invalid_and_beyond_last(self):
        status, body = self._get("/reputation?page_size=101")
        self.assertEqual(status, 400)
        self.assertIn("Page size must be between 1 and 100", body)
        status, body = self._get("/reputation?view=quests&page=99")
        self.assertEqual(status, 200)
        self.assertIn("beyond the last record", body)
        self.assertIn("<strong>4</strong> quests", body)

    def test_html_200_without_oracle(self):
        status, body = self._get("/reputation", port=self.nport)
        self.assertEqual(status, 200)
        self.assertIn("not available in this build", body)

    def test_faction_id_links_to_detail(self):
        # QA-26 YELLOW-1: the # column must link to /factions/{id}.
        status, body = self._get("/reputation")
        self.assertEqual(status, 200)
        self.assertIn('href="/factions/69"', body)
        self.assertIn('href="/factions/1"', body)

    def test_q_escaping(self):
        status, body = self._get("/reputation?q=%3Cscript%3E")
        self.assertEqual(status, 200)
        self.assertNotIn("<script>alert", body)


class TestFactionDetail(ReputationBase):
    """R2: /factions/{id} page + record/quests APIs over the R1 fixture,
    augmented in-place (per-request connections see the new rows) with a
    FactionGroup table, extra Faction columns, a 1-quest faction (9003),
    and an unresolved item link (999) for faction 69."""

    def setUp(self):
        super().setUp()
        conn = sqlite3.connect(self.db)
        try:
            conn.executescript(
                """
                CREATE TABLE FactionGroup (ID INTEGER, InternalName TEXT,
                                           Name_lang TEXT, MaskID INTEGER);
                INSERT INTO FactionGroup VALUES (1, 'SyntheticPlayer', '', 0);
                INSERT INTO FactionGroup VALUES (2, '', 'SyntheticAlliance', 0);
                ALTER TABLE Faction ADD COLUMN Expansion INTEGER;
                ALTER TABLE Faction ADD COLUMN FriendshipRepID INTEGER;
                ALTER TABLE Faction ADD COLUMN RenownFactionID INTEGER;
                ALTER TABLE Faction ADD COLUMN ParagonFactionID INTEGER;
                UPDATE Faction SET Expansion = 3 WHERE ID = 69;
                INSERT INTO Faction VALUES (9003, 'Synthetic Single', '', -3, 69, 0, 0, 0, 0);
                INSERT INTO FactionTemplate VALUES (4, 9003, 5);
                INSERT INTO ItemSparse VALUES (999, '', '', 0, 0, 0, 0, 69);
                INSERT INTO QuestV2 VALUES (106, 0, 0);
                """
            )
            conn.commit()
        finally:
            conn.close()
        conn = sqlite3.connect(self.oracle)
        try:
            conn.execute(
                "INSERT INTO quests VALUES (106,'Synthetic Single Quest',5,10,"
                "'Syntheticwood','[{\"id\": 288, \"kind\": \"npc\"}]','[]',"
                "'[{\"faction\": 9003, \"amount\": -42}]','world:questie')")
            conn.commit()
        finally:
            conn.close()

    def test_record_api_shape_and_provenance(self):
        status, data, raw = self._get_json("/api/v1/factions/69")
        self.assertEqual(status, 200)
        self.assertNotIn(SECRET_OTHER_VALUE, raw)
        self.assertEqual(data["kind"], "faction")
        self.assertEqual(data["id"], 69)
        self.assertEqual(data["availability"], "available")
        self.assertEqual(data["build"]["version"], "1.60.1.71542")
        self.assertEqual(data["build"]["locale"], "enUS")
        fields = data["fields"]
        self.assertEqual(fields["name"], "Synthetic Alpha")
        self.assertEqual(fields["description"], "Synthetic description.")
        self.assertEqual(fields["description_state"], "present")
        self.assertEqual(fields["reputation_index"], 21)
        self.assertEqual(fields["parent_id"], 470)
        self.assertEqual(fields["parent_name"], "Synthetic Parent")
        self.assertEqual(fields["template_rows"], 2)
        self.assertEqual(fields["item_link_rows"], 3)
        self.assertEqual(fields["rep_quest_count"], 3)
        self.assertEqual(fields["rep_pair_count"], 3)
        self.assertEqual(fields["conflict_quest_count"], 1)
        self.assertEqual(fields["expansion"], 3)
        self.assertEqual(fields["template_groups"], [
            {"template_id": 1, "faction_group": 1,
             "group_name": "SyntheticPlayer", "resolved": True},
            {"template_id": 2, "faction_group": 7,
             "group_name": None, "resolved": False},
        ])
        self.assertEqual([i["id"] for i in fields["item_links"]], [18, 25, 999])
        self.assertEqual(fields["item_links"][0]["name"], "Test Sword")
        self.assertIsNone(fields["item_links"][-1]["name"])
        prov = data["provenance"]
        self.assertEqual(prov["name"]["layer"], "client")
        self.assertEqual(prov["name"]["build"], "1.60.1.71542")
        self.assertEqual(prov["name"]["locale"], "enUS")
        self.assertEqual(prov["rep_quest_count"]["layer"], "world:questie")
        self.assertEqual(prov["rep_quest_count"]["build"], "1.60.1.69893")
        self.assertNotIn("other_value", raw)

    def test_record_api_empty_missing_and_zero_states(self):
        _, data, _ = self._get_json("/api/v1/factions/470")
        self.assertEqual(data["fields"]["reputation_index"], 0)
        self.assertIsNone(data["fields"]["description"])
        self.assertEqual(data["fields"]["description_state"], "missing")
        self.assertIn("description", data["missing"])
        self.assertIn("description_missing", data["gaps"])
        self.assertEqual(data["availability"], "partial")
        self.assertEqual(data["provenance"]["description"]["status"], "not_available")

        _, data, _ = self._get_json("/api/v1/factions/1")
        self.assertEqual(data["fields"]["description"], "")
        self.assertEqual(data["fields"]["description_state"], "empty")
        self.assertNotIn("description_missing", data["gaps"])
        self.assertEqual(data["fields"]["reputation_index"], -1)

        _, data, _ = self._get_json("/api/v1/factions/9002")
        self.assertIsNone(data["fields"]["name"])
        self.assertIn("name", data["missing"])
        self.assertEqual(data["fields"]["parent_name"], "Synthetic Alpha")

        _, data, _ = self._get_json("/api/v1/factions/9003")
        self.assertEqual(data["fields"]["rep_quest_count"], 1)
        self.assertEqual(data["fields"]["rep_pair_count"], 1)

    def test_record_api_unknown_invalid_and_unavailable(self):
        for path in ("/api/v1/factions/424242", "/api/v1/factions/424242/quests"):
            status, data, _ = self._get_json(path)
            self.assertEqual(status, 404, path)
            self.assertEqual(data["kind"], "faction")
            self.assertEqual(data["availability"], "not_available")
            self.assertEqual(data["fields"], {})
            self.assertEqual(data["missing"], ["record"])
            self.assertEqual(data["gaps"], ["faction_not_found"])
        for path in ("/api/v1/factions/abc", "/api/v1/factions/abc/quests"):
            status, data, _ = self._get_json(path)
            self.assertEqual((status, data["error"]), (400, "invalid_id"), path)
        for path in ("/api/v1/factions/69", "/api/v1/factions/69/quests"):
            status, data, _ = self._get_json(path, port=self.nport)
            self.assertEqual(status, 503, path)
            self.assertTrue(data["error"].endswith("_unavailable"), path)

    def test_quests_api_projection_and_parity(self):
        status, data, raw = self._get_json("/api/v1/factions/69/quests?page_size=100")
        self.assertEqual(status, 200)
        self.assertNotIn(SECRET_OTHER_VALUE, raw)
        self.assertEqual((data["faction_id"], data["total"], data["pages"]), (69, 3, 1))
        self.assertEqual([r["id"] for r in data["rows"]], [101, 102, 105])
        amounts = {r["id"]: r["amount"] for r in data["rows"]}
        self.assertEqual(amounts, {101: 25, 102: 6.25, 105: 10})
        by_id = {r["id"]: r for r in data["rows"]}
        self.assertFalse(by_id[102]["in_client"])
        self.assertTrue(by_id[102]["conflict"])
        self.assertEqual(by_id[102]["finishers"], [{"id": 55, "kind": "item"}])
        self.assertEqual(by_id[101]["givers"], [{"id": 288, "kind": "npc"}])
        # Parity with the hub quest view's chosen list, per quest.
        _, hub, _ = self._get_json(
            "/api/v1/reputation?view=quests&faction=69&page_size=100")
        for row in hub["rows"]:
            pair = next(e for e in row["reputation_rewards"]
                        if e["faction_id"] == 69)
            self.assertEqual(amounts[row["id"]], pair["amount"])

    def test_quests_api_paging_zero_single_and_invalid(self):
        status, data, _ = self._get_json("/api/v1/factions/69/quests?page=2&page_size=2")
        self.assertEqual((status, data["total"], data["pages"]), (200, 3, 2))
        self.assertEqual([r["id"] for r in data["rows"]], [105])
        status, data, _ = self._get_json("/api/v1/factions/69/quests?page=99")
        self.assertEqual((status, data["total"], data["rows"]), (200, 3, []))
        status, data, _ = self._get_json("/api/v1/factions/9001/quests")
        self.assertEqual((status, data["total"], data["rows"], data["pages"]), (200, 0, [], 0))
        status, data, _ = self._get_json("/api/v1/factions/9003/quests")
        self.assertEqual((status, data["total"]), (200, 1))
        self.assertEqual(data["rows"][0]["amount"], -42)
        for path, code in (
                ("/api/v1/factions/69/quests?page=0", "invalid_page"),
                ("/api/v1/factions/69/quests?page_size=101", "invalid_page_size"),
                ("/api/v1/factions/69/quests?page_size=0", "invalid_page_size")):
            status, data, _ = self._get_json(path)
            self.assertEqual((status, data["error"]), (400, code), path)

    def test_pair_math_over_all_factions(self):
        status, data, _ = self._get_json("/api/v1/reputation?page_size=100")
        self.assertEqual(status, 200)
        self.assertEqual(sum(r["rep_pair_count"] for r in data["rows"]),
                         data["counts"]["rep_pairs"])
        self.assertEqual(data["counts"]["rep_pairs"], 6)
        for row in data["rows"]:
            self.assertEqual(row["rep_pair_count"], row["rep_quest_count"], row["id"])

    def test_html_detail_many_rows(self):
        status, body = self._get("/factions/69")
        self.assertEqual(status, 200)
        self.assertNotIn(SECRET_OTHER_VALUE, body)
        self.assertIn("Synthetic Alpha", body)
        self.assertIn('href="/factions/470"', body)
        self.assertIn('href="/quests/101"', body)
        self.assertIn(">25</td>", body)
        self.assertIn(">6.25</td>", body)
        self.assertIn("ledger conflict", body)
        self.assertIn("Not in this client export", body)
        self.assertIn('href="/npcs/288"', body)
        self.assertIn('href="/items/55"', body)
        self.assertIn('href="/items/25"', body)
        self.assertIn("Worn Shortsword", body)
        self.assertIn("SyntheticPlayer", body)
        self.assertIn('class="rep-id">7</span>', body)
        self.assertIn("unmapped", body)
        self.assertIn('class="rep-id">999</span>', body)
        self.assertIn("(name not available)", body)
        self.assertIn("projection of", body)
        self.assertIn("Where this came from", body)
        self.assertIn('href="/api/v1/factions/69"', body)
        self.assertIn('href="/api/v1/factions/69/quests"', body)

    def test_html_detail_zero_one_and_empty_states(self):
        status, body = self._get("/factions/9001")
        self.assertEqual(status, 200)
        self.assertIn("No reputation rewards recorded for this faction.", body)
        self.assertIn('<span class="fv">-5</span>', body)
        self.assertIn("empty — present, no description", body)

        status, body = self._get("/factions/9003")
        self.assertEqual(status, 200)
        self.assertIn("Synthetic Single Quest", body)
        self.assertIn(">-42</td>", body)
        self.assertIn('href="/npcs/288"', body)
        self.assertIn('class="rep-id">5</span>', body)

        status, body = self._get("/factions/470")
        self.assertEqual(status, 200)
        self.assertIn('<span class="fv">0</span>', body)
        self.assertIn("not recorded", body)
        self.assertNotIn("empty — present, no description", body)

        status, body = self._get("/factions/1")
        self.assertEqual(status, 200)
        self.assertIn("empty — present, no description", body)
        self.assertIn("internal/template", body)

    def test_html_detail_errors_and_paging(self):
        status, body = self._get("/factions/424242")
        self.assertEqual(status, 404)
        self.assertIn("is not in this export", body)

        status, _ = self._get("/factions/abc")
        self.assertEqual(status, 400)

        status, body = self._get("/factions/69?page_size=101")
        self.assertEqual(status, 400)
        self.assertIn("Page size must be between 1 and 100", body)

        status, body = self._get("/factions/69?page=99")
        self.assertEqual(status, 200)
        self.assertIn("beyond the last record", body)

        status, body = self._get("/factions/69", port=self.nport)
        self.assertEqual(status, 503)
        self.assertIn("unavailable", body)

        status, body = self._get("/factions/69?page=2&page_size=2")
        self.assertEqual(status, 200)
        self.assertIn("Synthetic Dup", body)
        self.assertIn(">3</strong> quests", body)

    def test_determinism(self):
        _, first = self._get("/factions/69")
        _, second = self._get("/factions/69")
        self.assertEqual(first, second)
        _, _, raw1 = self._get_json("/api/v1/factions/69/quests?page_size=100")
        _, _, raw2 = self._get_json("/api/v1/factions/69/quests?page_size=100")
        self.assertEqual(raw1, raw2)


if __name__ == "__main__":
    unittest.main()
