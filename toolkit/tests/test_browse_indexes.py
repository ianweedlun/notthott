"""UX P0.2 browse/filter index tests (synthetic fixtures only).

Pins: SSR filter state in the query string for quests/items/spells/npcs/
objects; filters only where the wired layer carries the column (quest
side and NPC level range are Oracle-only; object type is never offered);
filtered counts agree with direct SQL on the same fixture; pagination
hrefs preserve filters and carry rel=prev/next; invalid values are a 400
(never a 500); every record href rendered answers 200.
"""

from __future__ import annotations

import html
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

from test_nav_indexes import make_client_db  # noqa: E402
from test_npc_object_search import make_world_db  # noqa: E402
from notthott.server import make_server  # noqa: E402


def make_spell_client_db(path: str) -> None:
    make_client_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE ChrClasses (ID INTEGER, Name_lang TEXT, SpellClassSet INTEGER);
            CREATE TABLE SpellClassOptions (ID INTEGER, SpellID INTEGER, SpellClassSet INTEGER);
            CREATE TABLE SpellLevels (ID INTEGER, SpellID INTEGER, SpellLevel INTEGER);
            """
        )
        conn.executemany("INSERT INTO ChrClasses VALUES (?,?,?)",
                         [(3, "Mage", 3), (4, "Warrior", 4)])
        conn.executemany("INSERT INTO SpellClassOptions VALUES (?,?,?)",
                         [(1, 1, 3), (2, 2, 4)])
        conn.executemany("INSERT INTO SpellLevels VALUES (?,?,?)",
                         [(1, 1, 10), (2, 2, 20), (3, 3, 30)])
        # InventoryType 0 (INVTYPE_NON_EQUIP): kept bucket, exact match.
        conn.execute(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (3001, 4, 0, 1, 0, 0)")
        conn.execute(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, "
            "RequiredLevel, OverallQualityID, InventoryType) "
            "VALUES (3001, 'Non-equip Widget', '', 5, 1, 1, 0)")
        conn.commit()
    finally:
        conn.close()


def make_oracle_db(path: str) -> None:
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE oracle_meta (key TEXT, value TEXT);
            CREATE TABLE quests (id INTEGER, title TEXT, level INTEGER,
                                 zone INTEGER, side INTEGER, min_level INTEGER);
            CREATE TABLE npcs (id INTEGER, name TEXT, level_min INTEGER,
                               level_max INTEGER, zone INTEGER);
            CREATE TABLE objects (id INTEGER, name TEXT, zone INTEGER, type INTEGER);
            """
        )
        conn.execute("INSERT INTO oracle_meta VALUES ('schema_version', '1')")
        conn.executemany("INSERT INTO quests VALUES (?,?,?,?,?,?)", [
            (9001, "Oracle Quest A", 20, 10, 1, 10),
            (9002, "Oracle Quest B", 12, 12, 2, 0),
            (9003, "Oracle Quest C", 30, 10, 0, 25),
            # F1/D5/F3 fixtures: NULL side/zone/level, an over-cap level,
            # and an unnamed (negative) zone id.
            (9201, "Oracle Quest No Side", 15, 10, None, 0),
            (9202, "Oracle Quest No Zone", 15, None, 1, 0),
            (9203, "Oracle Quest No Level", None, 10, 1, 0),
            (9204, "Oracle Quest Over Cap", 63, 10, 1, 0),
            (9205, "Oracle Quest Negative Zone", 18, -369, 2, 0),
        ])
        conn.executemany("INSERT INTO npcs VALUES (?,?,?,?,?)", [
            (111, "Oracle NPC A", 20, 21, 10),
            (222, "Oracle NPC B", 5, 5, 12),
        ])
        conn.executemany("INSERT INTO objects VALUES (?,?,?,?)", [
            (555, "Oracle Object A", 12, 8),
            (556, "Oracle Object B", 12, 7),
        ])
        conn.commit()
    finally:
        conn.close()


class BrowseBase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_spell_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.oracle = str(Path(self.tmp.name) / "oracle.sqlite")
        make_oracle_db(self.oracle)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers = []
        self.httpd, self.port = self._start(world_db=self.world)
        self.ohttpd, self.oport = self._start(oracle_db=self.oracle)

    def tearDown(self):
        for httpd in self._servers:
            httpd.shutdown()
            httpd.server_close()
        self.tmp.cleanup()

    def _start(self, *, world_db=None, oracle_db=None):
        httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=world_db, oracle_db=oracle_db,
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

    def _result_total(self, body: str) -> int:
        m = re.search(r"of <strong>([\d,]+)</strong> results", body)
        if m is None:
            m = re.search(r"<strong>([\d,]+)</strong> results", body)
        self.assertIsNotNone(m, "count line missing")
        return int(m.group(1).replace(",", ""))

    def _sql_count(self, db_path: str, sql: str, params=()) -> int:
        conn = sqlite3.connect(f"file:{db_path}?mode=ro", uri=True)
        try:
            return int(conn.execute(sql, params).fetchone()[0])
        finally:
            conn.close()


class TestBrowseWorldMode(BrowseBase):
    def test_quest_zone_filter_and_parity(self):
        status, body = self._get("/quests?zone=10")
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9001"', body)
        self.assertNotIn('href="/quests/9002"', body)
        self.assertIn("Testwood (ID 10)", body)  # decoded zone option label
        self.assertEqual(self._result_total(body), self._sql_count(
            self.world, "SELECT COUNT(DISTINCT id) FROM quests WHERE zone = 10"))

    def test_quest_level_band(self):
        status, body = self._get("/quests?level_min=15&level_max=25")
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9001"', body)
        self.assertNotIn('href="/quests/9002"', body)
        self.assertNotIn('href="/quests/9300"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.world,
            "SELECT COUNT(DISTINCT id) FROM quests WHERE level >= 15 AND level <= 25"))

    def test_quest_side_absent_in_world_mode(self):
        # The world layer has no side column: no control, no dead param.
        status, body = self._get("/quests")
        self.assertEqual(status, 200)
        self.assertIn('<form class="bfilters" method="get" action="/quests">', body)
        self.assertNotIn('name="side"', body)
        self.assertIn('name="zone"', body)
        self.assertIn('name="level_min"', body)

    def test_item_filters_and_parity(self):
        cases = [
            ("/items?quality=2", "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID WHERE s.OverallQualityID = 2",
             "/items/18", "/items/25"),
            ("/items?slot=21", "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "WHERE i.InventoryType = 21", "/items/1000", "/items/17"),
            ("/items?class=4", "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "WHERE i.ClassID = 4", "/items/17", "/items/25"),
            ("/items?level_min=5", "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID WHERE s.ItemLevel >= 5",
             "/items/18", "/items/1000"),
        ]
        for path, sql, present, absent in cases:
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200, path)
                self.assertIn(f'href="{present}"', body)
                self.assertNotIn(f'href="{absent}"', body)
                self.assertEqual(self._result_total(body),
                                 self._sql_count(self.db, sql), path)

    def test_spell_filters_and_parity(self):
        status, body = self._get("/spells?class=3")
        self.assertEqual(status, 200)
        self.assertIn('href="/spells/1"', body)
        self.assertIn("Mage", body)
        self.assertNotIn('href="/spells/2"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.db, "SELECT COUNT(DISTINCT s.ID) FROM Spell s "
                     "JOIN SpellClassOptions o ON o.SpellID = s.ID "
                     "WHERE o.SpellClassSet = 3"))
        status, body = self._get("/spells?level_min=15")
        self.assertEqual(status, 200)
        self.assertNotIn('href="/spells/1"', body)
        self.assertIn('href="/spells/2"', body)
        self.assertIn('href="/spells/3"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.db, "SELECT COUNT(DISTINCT s.ID) FROM Spell s "
                     "JOIN SpellLevels lv ON lv.SpellID = s.ID "
                     "WHERE lv.SpellLevel >= 15"))

    def test_npc_object_zone_filters(self):
        status, body = self._get("/npcs?zone=10")
        self.assertEqual(status, 200)
        self.assertIn('href="/npcs/111"', body)
        self.assertIn('href="/npcs/222"', body)
        self.assertNotIn('href="/npcs/9101"', body)
        # World NPC level is text: no level control in this mode.
        self.assertNotIn('name="level_min"', body)
        status, body = self._get("/objects?zone=12")
        self.assertEqual(status, 200)
        self.assertIn('href="/objects/555"', body)
        self.assertIn('href="/objects/556"', body)
        self.assertNotIn('href="/objects/6001"', body)
        # Object type has no verified decode: never offered.
        self.assertNotIn('name="type"', body)

    def test_pagination_preserves_filters(self):
        status, body = self._get("/items?class=2&page_size=2")
        self.assertEqual(status, 200)
        self.assertIn("capped at 2 per page", body)
        self.assertIn('rel="next"', body)
        m = re.search(r'rel="next" href="([^"]+)"', body)
        self.assertIsNotNone(m)
        self.assertIn("class=2", m.group(1))
        self.assertIn("page=2", m.group(1))
        status, page2 = self._get(html.unescape(m.group(1)))
        self.assertEqual(status, 200)
        self.assertIn('rel="prev"', page2)
        self.assertIn("Page 2 of", page2)

    def test_slot_zero_is_non_equippable(self):
        # F4: InventoryType 0 keeps its bucket but is labelled
        # “Non-equippable” (INVTYPE_NON_EQUIP), never a bare “Slot 0”.
        status, body = self._get("/items?slot=0")
        self.assertEqual(status, 200)
        self.assertIn('>Non-equippable</option>', body)
        self.assertNotIn('>Slot 0</option>', body)
        self.assertIn('href="/items/3001"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.db, "SELECT COUNT(DISTINCT i.ID) FROM Item i "
                     "WHERE i.InventoryType = 0"))

    def test_page_beyond_last_is_404_and_last_page_ok(self):
        # F2: page beyond the last page is a 404 (not a clamp), and the
        # pager never prints “Page N of M” with N > M.
        status, body = self._get("/items?page=9999")
        self.assertEqual(status, 404)
        self.assertNotIn("Page 9999 of", body)
        status, first = self._get("/items?page_size=2")
        self.assertEqual(status, 200)
        m = re.search(r"Page 1 of (\d+)", first)
        self.assertIsNotNone(m)
        last = int(m.group(1))
        self.assertGreater(last, 1)
        status, body = self._get(f"/items?page_size=2&page={last}")
        self.assertEqual(status, 200)
        self.assertIn(f"Page {last} of {last}", body)
        status, body = self._get(f"/items?page_size=2&page={last + 1}")
        self.assertEqual(status, 404)
        self.assertNotIn(f"Page {last + 1} of", body)
        self.assertIn("Go to the last page", body)

    def test_filtered_empty_state(self):
        status, body = self._get("/quests?zone=33&level_min=60")
        self.assertEqual(status, 200)
        self.assertIn("0</strong> results matching these filters", body)
        self.assertIn("No records match these filters", body)
        self.assertIn('href="/quests">Clear the filters</a>', body)

    def test_record_hrefs_answer_200(self):
        for path in ("/items?class=2&page_size=3", "/quests?zone=12",
                     "/spells?level_min=15", "/npcs?zone=10", "/objects?zone=12"):
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200, path)
                hrefs = sorted(set(re.findall(r'href="((?:/items|/quests|/spells|/npcs|/objects)/\d+)"', body)))
                self.assertTrue(hrefs, path)
                for href in hrefs:
                    s, _ = self._get(href)
                    self.assertEqual(s, 200, href)

    def test_invalid_params_are_400_never_500(self):
        bad = [
            "/quests?zone=99999", "/quests?zone=abc", "/quests?level_min=abc",
            "/quests?level_min=30&level_max=10", "/quests?page=0",
            "/quests?page=abc", "/quests?page_size=0", "/quests?page_size=101",
            "/quests?page_size=xyz", "/items?quality=99", "/items?class=x",
            "/items?slot=-1", "/spells?class=99", "/spells?level_max=1.5",
            "/quests?level_min=-5", "/quests?level_max=61",
            "/quests?level_min=61", "/items?level_min=-1",
            "/npcs?zone=",  # empty zone is unset (form Any) -> overridden below
        ]
        for path in bad[:-1]:
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 400, path)
                self.assertIn("Invalid filters", body)
                self.assertIn('href="/' + path.split("?")[0].lstrip("/") + '">Clear the filters</a>', body)
        # Empty select value = no filter (the form submits it for "Any").
        status, _ = self._get("/npcs?zone=")
        self.assertEqual(status, 200)

    def test_unfiltered_indexes_still_list(self):
        for path, needle in [("/quests", "/quests/9001"), ("/items", "/items/1000"),
                             ("/spells", "/spells/1"), ("/npcs", "/npcs/111"),
                             ("/objects", "/objects/555"), ("/zones", "/zones/10"),
                             ("/dungeons", "/dungeons/36")]:
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200, path)
                self.assertIn(f'href="{needle}"', body)


class TestBrowseOracleMode(BrowseBase):
    def test_quest_side_filter(self):
        status, body = self._get("/quests?side=1", self.oport)
        self.assertEqual(status, 200)
        self.assertIn("Alliance", body)
        self.assertIn('href="/quests/9001"', body)
        self.assertNotIn('href="/quests/9002"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.oracle, "SELECT COUNT(DISTINCT id) FROM quests WHERE side = 1"))
        status, _ = self._get("/quests?side=9", self.oport)
        self.assertEqual(status, 400)

    def test_quest_zone_and_level(self):
        status, body = self._get("/quests?zone=10&level_min=25", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9003"', body)
        self.assertNotIn('href="/quests/9001"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.oracle, "SELECT COUNT(DISTINCT id) FROM quests "
                         "WHERE zone = 10 AND level >= 25"))

    def test_npc_level_range_filter(self):
        status, body = self._get("/npcs?level_min=15", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/npcs/111"', body)   # range tops out at 21 >= 15
        self.assertNotIn('href="/npcs/222"', body)
        status, body = self._get("/npcs?level_max=10", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/npcs/222"', body)   # range starts at 5 <= 10
        self.assertNotIn('href="/npcs/111"', body)

    def test_object_zone_in_oracle_mode(self):
        status, body = self._get("/objects?zone=12", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/objects/555"', body)
        self.assertIn('href="/objects/556"', body)
        self.assertNotIn('name="type"', body)

    def test_quest_level_over_cap_clamped_and_labelled(self):
        # F1: bounds are 0-60 (400 outside, pinned in the invalid-params
        # list); a stored level above the cap counts as 60 in a band and
        # is labelled, not silently lost. NULL level stays out of bands.
        status, body = self._get("/quests?level_min=60&level_max=60", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9204"', body)
        self.assertIn("Level 63 (above the 60 cap)", body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.oracle, "SELECT COUNT(DISTINCT id) FROM quests "
                         "WHERE MIN(level, 60) = 60"))
        status, body = self._get("/quests?level_min=0", self.oport)
        self.assertEqual(status, 200)
        self.assertNotIn('href="/quests/9203"', body)  # NULL level excluded
        self.assertEqual(self._result_total(body), self._sql_count(
            self.oracle, "SELECT COUNT(DISTINCT id) FROM quests "
                         "WHERE MIN(level, 60) >= 0"))

    def test_unknown_side_zone_level_options(self):
        # D5: explicit “unknown” options reach NULL side/zone/level rows.
        cases = [
            ("/quests?side=unknown", "side IS NULL", "/quests/9201", "/quests/9001"),
            ("/quests?zone=unknown", "zone IS NULL", "/quests/9202", "/quests/9001"),
            ("/quests?level_unknown=unknown", "level IS NULL", "/quests/9203", "/quests/9001"),
        ]
        for path, predicate, present, absent in cases:
            with self.subTest(path=path):
                status, body = self._get(path, self.oport)
                self.assertEqual(status, 200, path)
                self.assertIn(f'href="{present}"', body)
                self.assertNotIn(f'href="{absent}"', body)
                self.assertEqual(self._result_total(body), self._sql_count(
                    self.oracle, f"SELECT COUNT(DISTINCT id) FROM quests WHERE {predicate}"))
        status, body = self._get("/quests", self.oport)
        self.assertIn("Unknown side (no side recorded)", body)
        self.assertIn("Unknown zone (no zone recorded)", body)
        self.assertIn("Unknown level (no level recorded)", body)
        # An unknown sentinel on a control without one stays a 400.
        status, _ = self._get("/quests?zone=unknown&side=99", self.oport)
        self.assertEqual(status, 400)

    def test_quest_unknown_option_not_duplicated_per_select(self):
        # QA23-RED-1: _select appends the "unknown" sentinel when
        # unknown_clause is set, so the level_unknown calls must not also
        # pass it explicitly — that rendered two value="unknown" options
        # (specific + generic labels) in the quest level select.
        status, body = self._get("/quests", self.oport)
        self.assertEqual(status, 200)
        selects = dict(re.findall(
            r'<select name="([^"]+)">(.*?)</select>', body, re.S))
        self.assertIn("level_unknown", selects)
        for name, inner in selects.items():
            if 'value="unknown"' in inner:
                self.assertEqual(inner.count('value="unknown"'), 1, name)
        self.assertEqual(selects["level_unknown"].count('value="unknown"'), 1)
        self.assertNotIn("Unknown (no value recorded)", body)

    def test_unnamed_zone_labelled_unknown_zone(self):
        # F3: an unnamed/negative zone renders “Unknown zone (ID n)” in
        # the option and the row detail; filtering by raw ID still works.
        status, body = self._get("/quests", self.oport)
        self.assertEqual(status, 200)
        self.assertIn("Unknown zone (ID -369)", body)
        self.assertNotIn(">Zone -369<", body)
        status, body = self._get("/quests?zone=-369", self.oport)
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9205"', body)
        self.assertEqual(self._result_total(body), self._sql_count(
            self.oracle, "SELECT COUNT(DISTINCT id) FROM quests WHERE zone = -369"))


class TestApiBrowseParity(BrowseBase):
    """F5: GET /api/v1/quests + /api/v1/items return the same sets as the
    HTML indexes (and direct SQL) for the same filter values, with the
    same 400s and the F2 page-beyond-last 404."""

    def _get_json(self, path, port=None):
        status, body = self._get(path, port)
        return status, (json.loads(body) if body else {}), body

    def _html_ids(self, body, plural):
        return [int(i) for i in re.findall(rf'href="/{plural}/(\d+)"', body)]

    def _assert_parity(self, html_path, api_path, db, sql, plural, port=None):
        h_status, body = self._get(html_path, port)
        self.assertEqual(h_status, 200, html_path)
        a_status, data, _ = self._get_json(api_path, port)
        self.assertEqual(a_status, 200, api_path)
        expected = self._sql_count(db, sql)
        self.assertEqual(self._result_total(body), expected, html_path)
        self.assertEqual(data["total"], expected, api_path)
        self.assertEqual(data["count"], len(data["results"]), api_path)
        self.assertEqual([r["id"] for r in data["results"]],
                         self._html_ids(body, plural), api_path)
        for r in data["results"]:
            self.assertEqual(r["path"], f"/{plural}/{r['id']}", api_path)
        return data

    def test_quest_api_parity_oracle(self):
        cases = [
            ("/quests", "/api/v1/quests",
             "SELECT COUNT(DISTINCT id) FROM quests"),
            ("/quests?zone=10", "/api/v1/quests?zone=10",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE zone = 10"),
            ("/quests?zone=-369", "/api/v1/quests?zone=-369",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE zone = -369"),
            ("/quests?side=1", "/api/v1/quests?side=1",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE side = 1"),
            ("/quests?side=unknown", "/api/v1/quests?side=unknown",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE side IS NULL"),
            ("/quests?zone=unknown", "/api/v1/quests?zone=unknown",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE zone IS NULL"),
            ("/quests?level_unknown=unknown",
             "/api/v1/quests?level_unknown=unknown",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE level IS NULL"),
            ("/quests?level_min=60&level_max=60",
             "/api/v1/quests?level_min=60&level_max=60",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE MIN(level, 60) = 60"),
            ("/quests?level_min=15&level_max=25",
             "/api/v1/quests?level_min=15&level_max=25",
             "SELECT COUNT(DISTINCT id) FROM quests "
             "WHERE MIN(level, 60) >= 15 AND MIN(level, 60) <= 25"),
            ("/quests?zone=10&side=1&level_min=10&level_max=30",
             "/api/v1/quests?zone=10&side=1&level_min=10&level_max=30",
             "SELECT COUNT(DISTINCT id) FROM quests WHERE zone = 10 "
             "AND side = 1 AND MIN(level, 60) >= 10 AND MIN(level, 60) <= 30"),
        ]
        for html_path, api_path, sql in cases:
            with self.subTest(api_path=api_path):
                data = self._assert_parity(
                    html_path, api_path, self.oracle, sql, "quests", self.oport)
                self.assertEqual(data["kind"], "quest")
                self.assertEqual(data["page"], 1)
                self.assertEqual(data["page_size"], 50)
        data = self._get_json("/api/v1/quests?zone=10&side=1", self.oport)[1]
        self.assertEqual(data["filters"], {"zone": 10, "side": 1})

    def test_item_api_parity(self):
        cases = [
            ("/items", "/api/v1/items",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i"),
            ("/items?quality=2", "/api/v1/items?quality=2",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID WHERE s.OverallQualityID = 2"),
            ("/items?slot=21", "/api/v1/items?slot=21",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i WHERE i.InventoryType = 21"),
            ("/items?slot=0", "/api/v1/items?slot=0",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i WHERE i.InventoryType = 0"),
            ("/items?class=4", "/api/v1/items?class=4",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i WHERE i.ClassID = 4"),
            ("/items?level_min=5", "/api/v1/items?level_min=5",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID WHERE s.ItemLevel >= 5"),
            ("/items?quality=2&slot=21&level_min=10&level_max=30",
             "/api/v1/items?quality=2&slot=21&level_min=10&level_max=30",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID WHERE s.OverallQualityID = 2 "
             "AND i.InventoryType = 21 AND s.ItemLevel >= 10 AND s.ItemLevel <= 30"),
            ("/items?class=2&level_max=30", "/api/v1/items?class=2&level_max=30",
             "SELECT COUNT(DISTINCT i.ID) FROM Item i "
             "JOIN ItemSparse s ON s.ID = i.ID "
             "WHERE i.ClassID = 2 AND s.ItemLevel <= 30"),
        ]
        for html_path, api_path, sql in cases:
            with self.subTest(api_path=api_path):
                data = self._assert_parity(html_path, api_path, self.db, sql, "items")
                self.assertEqual(data["kind"], "item")

    def test_api_pagination_matches_html(self):
        for page in (1, 2):
            h_status, body = self._get(f"/items?class=2&page_size=2&page={page}")
            self.assertEqual(h_status, 200)
            a_status, data, _ = self._get_json(
                f"/api/v1/items?class=2&page_size=2&page={page}")
            self.assertEqual(a_status, 200)
            self.assertEqual(data["page"], page)
            self.assertEqual(data["page_size"], 2)
            self.assertEqual(data["total"], self._result_total(body))
            self.assertGreater(data["pages"], 1)
            self.assertEqual([r["id"] for r in data["results"]],
                             self._html_ids(body, "items"))

    def test_api_trailing_slash_is_the_list(self):
        status, data, _ = self._get_json("/api/v1/items/?slot=0")
        self.assertEqual(status, 200)
        self.assertEqual(data["kind"], "item")
        self.assertEqual(data["filters"], {"slot": 0})
        status, data, _ = self._get_json("/api/v1/quests/?zone=10", self.oport)
        self.assertEqual(status, 200)
        self.assertEqual(data["kind"], "quest")

    def test_api_invalid_filters_are_400_like_the_pages(self):
        cases = [
            ("/quests?side=9", "/api/v1/quests?side=9", self.oport),
            ("/quests?zone=abc", "/api/v1/quests?zone=abc", self.oport),
            ("/quests?level_min=61", "/api/v1/quests?level_min=61", self.oport),
            ("/quests?level_max=-1", "/api/v1/quests?level_max=-1", self.oport),
            ("/quests?level_min=30&level_max=10",
             "/api/v1/quests?level_min=30&level_max=10", self.oport),
            ("/quests?page=0", "/api/v1/quests?page=0", self.oport),
            ("/quests?page_size=101", "/api/v1/quests?page_size=101", self.oport),
            ("/items?quality=99", "/api/v1/items?quality=99", None),
            ("/items?slot=-1", "/api/v1/items?slot=-1", None),
            ("/items?class=x", "/api/v1/items?class=x", None),
            ("/items?level_max=1.5", "/api/v1/items?level_max=1.5", None),
            ("/items?level_min=-1", "/api/v1/items?level_min=-1", None),
        ]
        for html_path, api_path, port in cases:
            with self.subTest(api_path=api_path):
                h_status, _ = self._get(html_path, port)
                self.assertEqual(h_status, 400, html_path)
                a_status, data, _ = self._get_json(api_path, port)
                self.assertEqual(a_status, 400, api_path)
                self.assertEqual(data["error"], "invalid_filters")
                self.assertTrue(data["errors"], api_path)

    def test_api_page_beyond_last_is_404_like_the_pages(self):
        h_status, _ = self._get("/items?page=9999")
        self.assertEqual(h_status, 404)
        a_status, data, _ = self._get_json("/api/v1/items?page=9999")
        self.assertEqual(a_status, 404)
        self.assertEqual(data["error"], "page_not_found")
        self.assertEqual(data["page"], 9999)
        self.assertEqual(data["total"], self._sql_count(
            self.db, "SELECT COUNT(DISTINCT i.ID) FROM Item i"))
        self.assertEqual(data["last_page"],
                         -(-data["total"] // 50))
        a_status, data, _ = self._get_json("/api/v1/quests?page=9999", self.oport)
        self.assertEqual(a_status, 404)
        self.assertEqual(data["error"], "page_not_found")

    def test_api_world_mode_quest_side_param_ignored_like_html(self):
        # World layer has no side column: the HTML index offers no side
        # control and ignores the param; the API matches exactly.
        data = self._assert_parity(
            "/quests?side=1", "/api/v1/quests?side=1", self.world,
            "SELECT COUNT(DISTINCT id) FROM quests", "quests")
        self.assertEqual(data["filters"], {})

    def test_api_list_does_not_shadow_single_records(self):
        status, data, _ = self._get_json("/api/v1/items/25")
        self.assertEqual(status, 200)
        self.assertEqual(data["id"], 25)
        # World-mode port: the Oracle-mode fixture server has no world DB,
        # so its quest record route is a 503 by existing design.
        status, data, _ = self._get_json("/api/v1/quests/9001")
        self.assertEqual(status, 200)
        self.assertEqual(data["id"], 9001)

    def test_api_lists_validate_against_openapi(self):
        try:
            import jsonschema  # noqa: F401
            import yaml  # noqa: F401
        except ImportError:
            self.skipTest("install test extras: pip install -e './toolkit[test]'")
        from test_openapi_contract import validate_schema
        spec = yaml.safe_load(
            (Path(__file__).resolve().parents[1] / "openapi.yaml").read_text(
                encoding="utf-8"))
        components = spec["components"]["schemas"]
        status, data, _ = self._get_json("/api/v1/quests?zone=10", self.oport)
        self.assertEqual(status, 200)
        validate_schema(data, "QuestList", components)
        status, data, _ = self._get_json("/api/v1/items?slot=0")
        self.assertEqual(status, 200)
        validate_schema(data, "ItemList", components)
        # An item with no sparse row: name/quality/level are explicit nulls.
        status, data, _ = self._get_json("/api/v1/items?slot=21")
        self.assertEqual(status, 200)
        hit17 = next((r for r in data["results"] if r["id"] == 17), None)
        if hit17 is not None:
            self.assertIsNone(hit17["quality_id"])
            self.assertIsNone(hit17["item_level"])


class TestBrowseIcons(unittest.TestCase):
    """/items and /spells browse rows render sidecar icons or honest placeholders."""

    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.root = Path(self.tmp.name)
        self.db = str(self.root / "export.sqlite")
        make_spell_client_db(self.db)
        conn = sqlite3.connect(self.db)
        try:
            # Item 18/25/1000 exist in make_client_db; give 18 a present PNG,
            # 25 a nonzero FDID whose PNG is absent from icons_dir, and 3001
            # already has IconFileDataID=0.
            conn.execute("UPDATE Item SET IconFileDataID = 50001 WHERE ID = 18")
            conn.execute("UPDATE Item SET IconFileDataID = 50002 WHERE ID = 25")
            conn.execute(
                "CREATE TABLE IF NOT EXISTS SpellMisc(ID INTEGER PRIMARY KEY, "
                "DifficultyID INTEGER, SpellIconFileDataID INTEGER, SpellID INTEGER)"
            )
            # Spell 1 = present PNG (60001, two DifficultyID rows -> must not duplicate),
            # Spell 2 = stored 0 sentinel, Spell 3 = nonzero FDID with absent PNG (60002).
            conn.executemany(
                "INSERT INTO SpellMisc(DifficultyID, SpellIconFileDataID, SpellID) "
                "VALUES (?, ?, ?)",
                [(0, 60001, 1), (1, 60001, 1), (0, 0, 2), (0, 60002, 3)],
            )
            conn.commit()
        finally:
            conn.close()
        self.icons = self.root / "icons"
        self.icons.mkdir()
        (self.icons / "50001.png").write_bytes(b"\x89PNG\r\n\x1a\nitem")
        (self.icons / "60001.png").write_bytes(b"\x89PNG\r\n\x1a\nspell")
        self.world = str(self.root / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(self.root / "corrections.jsonl")
        self.log = str(self.root / "access.jsonl")
        self.httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=self.world, icons_dir=str(self.icons),
        )
        self.port = self.httpd.server_address[1]
        threading.Thread(target=self.httpd.serve_forever, daemon=True).start()
        self.noicon_httpd = make_server(
            self.db, self.audit, "127.0.0.1", 0,
            log_path=self.log, world_db=self.world,
        )
        self.noicon_port = self.noicon_httpd.server_address[1]
        threading.Thread(target=self.noicon_httpd.serve_forever, daemon=True).start()

    def tearDown(self):
        self.httpd.shutdown()
        self.httpd.server_close()
        self.noicon_httpd.shutdown()
        self.noicon_httpd.server_close()
        self.tmp.cleanup()

    def _get(self, path: str, port: int | None = None) -> tuple[int, str]:
        url = f"http://127.0.0.1:{port or self.port}{path}"
        with urllib.request.urlopen(url, timeout=5) as resp:
            return resp.status, resp.read().decode()

    def _row_for(self, body: str, href: str) -> str:
        m = re.search(
            rf'<li><a class="srow" href="{re.escape(href)}">.*?</a></li>',
            body,
            re.DOTALL,
        )
        self.assertIsNotNone(m, f"row for {href} missing")
        assert m is not None
        return m.group(0)

    def test_items_browse_icons_and_placeholders(self):
        status, body = self._get("/items?page_size=100")
        self.assertEqual(status, 200)
        self.assertNotIn('<img src=""', body)
        self.assertNotIn('src=""', body)

        row18 = self._row_for(body, "/items/18")
        self.assertIn('data-icon-state="image"', row18)
        self.assertIn('<img src="/icons/50001.png" alt="', row18)
        self.assertIn('loading="lazy"', row18)
        self.assertNotIn('onerror', row18)

        # Absent PNG on disk -> placeholder, no <img>
        row25 = self._row_for(body, "/items/25")
        self.assertIn('data-icon-state="placeholder"', row25)
        self.assertNotIn('<img', row25)

        # FDID 0 -> placeholder, no <img>
        row3001 = self._row_for(body, "/items/3001")
        self.assertIn('data-icon-state="placeholder"', row3001)
        self.assertNotIn('<img', row3001)

        # Pagination preserves icon rendering on page 2.
        st2, body2 = self._get("/items?page=2")
        self.assertEqual(st2, 200)
        self.assertIn('data-icon-state="image"', self._row_for(body2, "/items/18"))

    def test_spells_browse_icons_and_placeholders(self):
        status, body = self._get("/spells")
        self.assertEqual(status, 200)
        self.assertNotIn('<img src=""', body)
        self.assertNotIn('src=""', body)
        # Multiple DifficultyID rows in SpellMisc must not duplicate spell 1.
        self.assertEqual(body.count('href="/spells/1"'), 1)

        row1 = self._row_for(body, "/spells/1")
        self.assertIn('data-icon-state="image"', row1)
        self.assertIn('<img src="/icons/60001.png" alt="', row1)
        self.assertIn('loading="lazy"', row1)

        row2 = self._row_for(body, "/spells/2")
        self.assertIn('data-icon-state="placeholder"', row2)
        self.assertNotIn('<img', row2)

        row3 = self._row_for(body, "/spells/3")
        self.assertIn('data-icon-state="placeholder"', row3)
        self.assertNotIn('<img', row3)

    def test_no_icons_dir_renders_placeholders_and_other_kinds_untouched(self):
        status, ibody = self._get("/items", self.noicon_port)
        self.assertEqual(status, 200)
        self.assertNotIn('<img', ibody)
        self.assertIn('data-icon-state="placeholder"', ibody)

        status, qbody = self._get("/quests")
        self.assertEqual(status, 200)
        self.assertNotIn('class="ric"', qbody)
        self.assertNotIn('<img', qbody)


if __name__ == "__main__":
    unittest.main()
