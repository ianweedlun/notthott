"""UX P0.1 nav + home IA + browse-index tests (synthetic fixtures only).

Pins: real site chrome on every HTML kind (no dead `nolink`/`#` hrefs),
every nav href answers 200 on a throwaway server, home kind counts are
derived from the fixture DBs (never hardcoded), every live kind is
reachable home -> index -> record (<=2 clicks), index pagination works,
an unwired layer renders an honest not-available index (never a nav 404),
and the <=480px footer padding fix is in the shell CSS.
"""

from __future__ import annotations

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

from test_npc_object_search import make_client_db as make_base_client_db  # noqa: E402
from test_npc_object_search import make_world_db  # noqa: E402
from test_data_releases import make_release_index  # noqa: E402
from test_diff_page import ERA_META, LIVE_META_FRESH, build_diff_artifact  # noqa: E402
from notthott import server as server_mod  # noqa: E402
from notthott.server import make_server  # noqa: E402

NAV_HREFS = [
    "/quests", "/spells", "/items", "/npcs", "/objects", "/zones",
    "/dungeons", "/item-sets", "/reputation", "/diff", "/data-releases",
    "/ask", "/corrections", "/embed",
    "/api/v1/openapi.json",
]
RECORD_PAGES = [
    "/items/25", "/spells/1", "/quests/9001", "/npcs/111", "/objects/555",
    "/zones/10", "/dungeons/36", "/item-sets/201",
]


def make_client_db(path: str) -> None:
    make_base_client_db(path)
    conn = sqlite3.connect(path)
    try:
        conn.executescript(
            """
            CREATE TABLE Map (ID INTEGER, MapName_lang TEXT, InstanceType INTEGER,
                              AreaTableID INTEGER);
            CREATE TABLE DungeonEncounter (ID INTEGER, Name_lang TEXT, MapID INTEGER,
                                           DifficultyID INTEGER, OrderIndex INTEGER);
            CREATE TABLE ItemSet (ID INTEGER, Name_lang TEXT, SetFlags INTEGER,
                                  RequiredSkill INTEGER, RequiredSkillRank INTEGER,
                                  ItemID_0 INTEGER, ItemID_1 INTEGER, ItemID_2 INTEGER);
            """
        )
        conn.executemany(
            "INSERT INTO Map VALUES (?,?,?,?)",
            [(0, "Synthetic Kingdoms", 0, 0), (13, "Test Dungeon", 1, 0),
             (36, "Synthetic Deadmines", 1, 10), (409, "Synthetic Raid", 2, 10)],
        )
        conn.executemany(
            "INSERT INTO DungeonEncounter VALUES (?,?,?,?,?)",
            [(901, "Synthetic Giver", 36, 0, 0), (911, "Synthetic Boss", 409, 0, 0)],
        )
        conn.execute(
            "INSERT INTO ItemSet VALUES (201, 'Synthetic Regalia', 0, 0, 0, 25, 18, 17)"
        )
        # 60 extra items so the items index paginates at 50/page.
        conn.executemany(
            "INSERT INTO Item(ID, ClassID, SubclassID, Material, InventoryType, IconFileDataID) "
            "VALUES (?,?,?,?,?,?)",
            [(1000 + i, 2, 7, 1, 21, 0) for i in range(60)],
        )
        conn.executemany(
            "INSERT INTO ItemSparse(ID, Display_lang, Description_lang, ItemLevel, "
            "RequiredLevel, OverallQualityID, InventoryType) VALUES (?,?,?,?,?,?,?)",
            [(1000 + i, f"Paged Item {i:02d}", "", 1, 1, 1, 21) for i in range(60)],
        )
        conn.commit()
    finally:
        conn.close()


class NavIndexBase(unittest.TestCase):
    def setUp(self):
        self.tmp = tempfile.TemporaryDirectory()
        self.db = str(Path(self.tmp.name) / "export.sqlite")
        make_client_db(self.db)
        self.world = str(Path(self.tmp.name) / "world.sqlite")
        make_world_db(self.world)
        self.audit = str(Path(self.tmp.name) / "corrections.jsonl")
        self.log = str(Path(self.tmp.name) / "access.jsonl")
        self._servers = []
        # Diff + data-release fixtures (DIFF-PAGE-BRIEF slices 1+3): the new
        # nav hrefs must answer 200 on the throwaway server — engine-produced
        # mini artifact + synthetic release index (synthetic fixtures only).
        self.diff_db = build_diff_artifact(
            self.tmp.name, "nav-cross", LIVE_META_FRESH, ERA_META)
        self.release_index = make_release_index(
            str(Path(self.tmp.name) / "nav-index.json"))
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
            diff_db=getattr(self, "diff_db", None),
            diff_policy="live_vs_era",
            release_index=getattr(self, "release_index", None),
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

    def _nav_block(self, body: str) -> str:
        match = re.search(r'<span class="navlinks">(.*?)</span>', body, re.S)
        self.assertIsNotNone(match, "navlinks block missing")
        return match.group(1)


class TestNavChrome(NavIndexBase):
    def test_nav_on_every_html_kind(self):
        pages = ["/", "/search", "/ask", "/embed", "/corrections", *RECORD_PAGES]
        for path in pages:
            with self.subTest(path=path):
                status, body = self._get(path)
                self.assertEqual(status, 200, path)
                nav = self._nav_block(body)
                for href in NAV_HREFS:
                    self.assertIn(f'href="{href}"', nav, f"{href} missing from nav on {path}")
                self.assertNotIn('href="#"', nav)
                self.assertNotIn("nolink", nav)

    def test_every_nav_href_answers_200(self):
        for href in NAV_HREFS + ["/"]:
            with self.subTest(href=href):
                status, _ = self._get(href)
                self.assertEqual(status, 200, href)

    def test_no_dead_hrefs_in_nav(self):
        _, body = self._get("/")
        for href in re.findall(r'href="([^"]+)"', self._nav_block(body)):
            self.assertNotEqual(href, "#")
            self.assertTrue(href.startswith("/") or href.startswith("http"), href)


class TestHomeKinds(NavIndexBase):
    def test_home_lists_kinds_with_db_derived_counts(self):
        status, body = self._get("/")
        self.assertEqual(status, 200)
        self.assertIn("Don’t search.", body)  # identity preserved
        # Derived, not hardcoded: query the fixtures directly.
        client = sqlite3.connect(f"file:{self.db}?mode=ro", uri=True)
        world = sqlite3.connect(f"file:{self.world}?mode=ro", uri=True)
        try:
            expected = {
                "items": client.execute("SELECT COUNT(DISTINCT ID) FROM Item").fetchone()[0],
                "spells": client.execute("SELECT COUNT(DISTINCT ID) FROM Spell").fetchone()[0],
                "zones": client.execute("SELECT COUNT(*) FROM AreaTable").fetchone()[0],
                "dungeons": client.execute(
                    "SELECT COUNT(DISTINCT m.ID) FROM Map m "
                    "JOIN (SELECT DISTINCT MapID FROM DungeonEncounter) e ON e.MapID=m.ID "
                    "WHERE m.InstanceType IN (1,2) AND m.ID != 13").fetchone()[0],
                "item-sets": client.execute("SELECT COUNT(*) FROM ItemSet").fetchone()[0],
                "quests": world.execute("SELECT COUNT(DISTINCT id) FROM quests").fetchone()[0],
                "npcs": world.execute("SELECT COUNT(DISTINCT id) FROM npcs").fetchone()[0],
                "objects": world.execute("SELECT COUNT(DISTINCT id) FROM objects").fetchone()[0],
            }
        finally:
            client.close()
            world.close()
        for plural, count in expected.items():
            with self.subTest(plural=plural):
                self.assertIn(f'href="/{plural}"', body)
                self.assertIn(f"{count:,} records in this build", body)

    def test_every_kind_reachable_in_two_clicks(self):
        # Click 1: home -> index. Click 2: index -> a live record page.
        _, home = self._get("/")
        probes = {
            "/items": "/items/1000", "/spells": "/spells/1",
            "/quests": "/quests/9001", "/npcs": "/npcs/111",
            "/objects": "/objects/555", "/zones": "/zones/10",
            "/dungeons": "/dungeons/36", "/item-sets": "/item-sets/201",
        }
        for index_path, record_path in probes.items():
            with self.subTest(index=index_path):
                self.assertIn(f'href="{index_path}"', home)
                status, index_body = self._get(index_path)
                self.assertEqual(status, 200, index_path)
                self.assertIn(f'href="{record_path}"', index_body)
                status, _ = self._get(record_path)
                self.assertEqual(status, 200, record_path)


class TestIndexes(NavIndexBase):
    def test_index_lists_records_and_counts(self):
        status, body = self._get("/quests")
        self.assertEqual(status, 200)
        self.assertIn('href="/quests/9001"', body)
        self.assertIn("Synthetic Quest", body)

    def test_index_pagination(self):
        status, body = self._get("/items")
        self.assertEqual(status, 200)
        self.assertIn('href="/items?page=2"', body)
        status, page2 = self._get("/items?page=2")
        self.assertEqual(status, 200)
        self.assertIn('href="/items?page=1"', page2)
        self.assertIn("Page 2", page2)

    def test_index_beyond_last_page_is_404(self):
        # F2 (owner ruling): a page beyond the last is a 404, never a
        # clamp and never “Page 9999 of …” with N > M.
        status, body = self._get("/items?page=9999")
        self.assertEqual(status, 404)
        self.assertNotIn("Page 9999 of", body)
        self.assertIn("Go to the last page", body)

    def test_kind_page_helper_paginates(self):
        conn = sqlite3.connect(f"file:{self.db}?mode=ro", uri=True)
        conn.row_factory = sqlite3.Row
        wconn = sqlite3.connect(f"file:{self.world}?mode=ro", uri=True)
        wconn.row_factory = sqlite3.Row
        try:
            rows, total, unavail = server_mod._kind_page("item", conn, wconn, wconn, 2, per_page=2)
            self.assertFalse(unavail)
            self.assertGreaterEqual(total, 4)
            self.assertEqual(len(rows), 2)
            counts = server_mod._kind_counts(conn, wconn, wconn)
            self.assertEqual(counts["item"], total)
            self.assertIsNotNone(counts["quest"])
            self.assertIsNotNone(counts["dungeon"])
        finally:
            conn.close()
            wconn.close()

    def test_unwired_layer_index_is_200_not_available(self):
        _, port = self._start(world_db=None)
        for path in ("/quests", "/npcs", "/objects"):
            with self.subTest(path=path):
                status, body = self._get(path, port)
                self.assertEqual(status, 200, path)
                self.assertIn("not available in this build", body)
        # Client-backed indexes still work without the world layer.
        status, body = self._get("/items", port)
        self.assertEqual(status, 200)
        self.assertIn('href="/items/1000"', body)
        status, body = self._get("/dungeons", port)
        self.assertEqual(status, 200)
        self.assertIn('href="/dungeons/36"', body)


class TestFooter390(unittest.TestCase):
    def test_footer_has_horizontal_padding_at_narrow_widths(self):
        css = server_mod._SHELL_CSS
        self.assertIn("footer { border-top:", css)
        # >=16px horizontal padding on footer itself (<=720px media block),
        # so footer > div and p.disclaimer never touch the viewport edge.
        self.assertIn("footer { padding: 22px 16px 0; }", css)


if __name__ == "__main__":
    unittest.main()
